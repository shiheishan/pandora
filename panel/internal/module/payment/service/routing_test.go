package service

import (
	"testing"
	"time"

	"github.com/aegispanel/aegis/internal/module/payment/repo"
	"github.com/google/uuid"
)

func TestRoutingWeightedTickets(t *testing.T) {
	r := routeTracker{evidence: []repo.RouteEvidence{
		{Code: "a", Method: "pay", Samples: 4},
		{Code: "b", Method: "pay", Samples: 4, Successes: 4},
		{Code: "c", Method: "pay", Samples: 1},
	}}
	m := r.snapshot(time.Now())
	counts := map[string]int{}
	for ticket := range 150 {
		ps := []PaymentMethod{{Provider: "a", Method: "pay"}, {Provider: "b", Method: "other"}, {Provider: "b", Method: "pay"}, {Provider: "c", Method: "pay"}}
		m.rank(ps, []int{0, 2, 3}, nil, func(total int) int {
			if total != 150 {
				t.Fatalf("总权重=%d", total)
			}
			return ticket
		})
		counts[ps[0].Provider]++
		if ps[1].Method != "other" || (ticket >= 100 && (ps[2].Provider != "a" || ps[3].Provider != "b")) {
			t.Fatalf("顺序=%v", ps)
		}
	}
	if counts["a"] != 25 || counts["b"] != 75 || counts["c"] != 50 {
		t.Fatal(counts)
	}
}

func TestRoutingCooldown(t *testing.T) {
	now := time.Now()
	s := Service{now: func() time.Time { return now }}
	s.routing.nextRefresh = now.Add(time.Hour)
	k := routeKey{"a", "pay"}
	check := func(state string, weight int) {
		t.Helper()
		m := s.routeSnapshot(t.Context())
		if h := m.health(k); h.State != state || h.Weight != weight || (state != "healthy" && h.LastIssueAt == nil) {
			t.Fatalf("期望 %s，实际 %+v", state, h)
		}
		if m.health(routeKey{"a", "other"}).Weight != 50 {
			t.Fatal("波及其他方式")
		}
	}
	u := uuid.New()
	for range 8 {
		s.noteRouteFailure("a", "pay", u)
	}
	check("degraded", 25)
	s.noteRouteFailure("a", "pay", uuid.New())
	check("paused", 0)
	list := func() []PaymentMethod {
		return s.routeMethods(t.Context(), []PaymentMethod{{Provider: "a", Method: "pay"}, {Provider: "x"}, {Provider: "b", Method: "pay"}, {Provider: "y"}}, nil)
	}
	if got := list(); len(got) != 3 || got[0].Provider != "b" || got[1].Provider != "x" || got[2].Provider != "y" {
		t.Fatal(got)
	}
	for range 2 {
		s.noteRouteFailure("b", "pay", uuid.New())
	}
	if got := list(); len(got) != 4 || got[0].Provider != "a" || got[2].Provider != "b" {
		t.Fatal(got)
	}
	now = now.Add(2 * time.Minute)
	check("recovering", 2)
	now = now.Add(8 * time.Minute)
	check("healthy", 50)
}

// 定时连通测试：连续两次没连通的渠道暂停（不论有没有到账记录），一次不算；复测连通后恢复；同一方式全被暂停时保留兜底、不删。
func TestRoutingPausesUnreachableProvider(t *testing.T) {
	now := time.Now()
	s := Service{now: func() time.Time { return now }}
	s.routing.nextRefresh = now.Add(time.Hour)
	s.routing.evidence = []repo.RouteEvidence{{Code: "a", Method: "pay", Samples: 6, Successes: 6}}
	list := func() []string {
		got := s.routeMethods(t.Context(), []PaymentMethod{{Provider: "a", Method: "pay"}, {Provider: "b", Method: "pay"}, {Provider: "c"}}, nil)
		var out []string
		for _, p := range got {
			out = append(out, p.Provider)
		}
		return out
	}
	ping := func(okA, okB bool) []ProviderPing {
		res := []ProviderPing{{Code: "a", OK: okA}, {Code: "b", OK: okB}, {Code: "c", OK: true}}
		s.notePings(res)
		return res
	}
	if res := ping(false, true); res[0].Fails != 1 || res[1].Fails != 0 || len(list()) != 3 {
		t.Fatalf("一次没连通不暂停：%+v %v", res, list())
	}
	if h := s.routeSnapshot(t.Context()).health(routeKey{"a", "pay"}); h.Weight == 0 {
		t.Fatalf("一次没连通不该暂停：%+v", h)
	}
	res := ping(false, true)
	if h := s.routeSnapshot(t.Context()).health(routeKey{"a", "pay"}); res[0].Fails != 2 || h.State != "paused" || h.Weight != 0 || h.LastIssueAt == nil {
		t.Fatalf("连续两次没连通该暂停（有到账记录也一样）：%+v %+v", res, h)
	}
	if got := list(); len(got) != 2 || got[0] != "b" || got[1] != "c" {
		t.Fatalf("暂停的渠道不该再列出、也不该被换到：%v", got)
	}
	// 两个都连不通：这个方式无路可付，保留兜底
	ping(false, false)
	ping(false, false)
	if got := list(); len(got) != 3 {
		t.Fatalf("全被暂停时不删：%v", got)
	}
	// 复测连通：恢复成按到账算的权重，计数清零
	res = ping(true, true)
	if h := s.routeSnapshot(t.Context()).health(routeKey{"a", "pay"}); res[0].Fails != 0 || h.State != "healthy" || h.Weight <= 50 {
		t.Fatalf("连通后该恢复：%+v %+v", res, h)
	}
	if res := ping(false, true); res[0].Fails != 1 || len(list()) != 3 {
		t.Fatalf("连通过之后重新计数：%+v", res)
	}
}
