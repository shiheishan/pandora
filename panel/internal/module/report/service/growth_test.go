package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	identitysvc "github.com/aegispanel/aegis/internal/module/identity/service"
	ordersvc "github.com/aegispanel/aegis/internal/module/order/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
)

// growthFakes 是按来源看与续费批次要的属主读数。
type growthFakes struct {
	signups  []identitysvc.SignupWithSource
	visits   map[string]int64
	paid     map[uuid.UUID]decimal.Decimal
	periods  []subsvc.RenewalPeriod
	firstSub *time.Time
	logins   map[uuid.UUID]time.Time
	newBuys  map[uuid.UUID][]time.Time
}

func (f *fakePorts) SignupsWithSource(context.Context, time.Time, time.Time) ([]identitysvc.SignupWithSource, error) {
	return f.growth.signups, f.err("SignupsWithSource")
}

func (f *fakePorts) InviteVisitsByCode(context.Context, string, string) (map[string]int64, error) {
	return f.growth.visits, f.err("InviteVisitsByCode")
}

func (f *fakePorts) LastLogins(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]time.Time, error) {
	out := map[uuid.UUID]time.Time{}
	for _, id := range ids {
		if t, ok := f.growth.logins[id]; ok {
			out[id] = t
		}
	}
	return out, f.err("LastLogins")
}

func (f *fakePorts) SignupPaidByUsers(_ context.Context, at map[uuid.UUID]time.Time) (map[uuid.UUID]ordersvc.SignupPaid, error) {
	out := map[uuid.UUID]ordersvc.SignupPaid{}
	for id := range at {
		if p, ok := f.growth.paid[id]; ok {
			out[id] = ordersvc.SignupPaid{Paid30d: p}
		}
	}
	return out, f.err("SignupPaidByUsers")
}

func (f *fakePorts) FulfilledNewOrderTimes(_ context.Context, ids []uuid.UUID, _, _ time.Time) (map[uuid.UUID][]time.Time, error) {
	out := map[uuid.UUID][]time.Time{}
	for _, id := range ids {
		if t, ok := f.growth.newBuys[id]; ok {
			out[id] = t
		}
	}
	return out, f.err("FulfilledNewOrderTimes")
}

func (f *fakePorts) RenewalPeriods(context.Context, time.Time, time.Time) ([]subsvc.RenewalPeriod, error) {
	return f.growth.periods, f.err("RenewalPeriods")
}

func (f *fakePorts) FirstSubscriptionAt(context.Context) (*time.Time, error) {
	return f.growth.firstSub, f.err("FirstSubscriptionAt")
}

var cst = time.FixedZone("CST", 8*3600)

// 续费批次：testNow 是 2026-03-10（周二）10:30 +08，12 周从 2025-12-22 那周起。
// 第 8 批（02-16 那周）四期：A 在本面板买的、到期后正好 14 天续上（算续了）；B 迁入、主人在开始用那天的 09:00 登录过（早于第一份订阅建立的时刻、
// 晚于那天零点，算到过）、续晚了 1 分钟但到期前正好 7 天新买了一份（算续了）；E 新买的两单各差 1 秒落在窗外（没续）；F 提前 3 天续（算续了）。
// C 迁入、主人只在开始用前一天登录过，D 迁入、从没登录过，都不算。F 第二期周一 00:30 到期落在下一批。A 另有一期早于第一批，不算。
func TestRenewalCohorts(t *testing.T) {
	e := newTestEnv()
	g := &e.ports.growth
	first := time.Date(2025, 11, 4, 22, 25, 0, 0, cst)
	g.firstSub = &first
	a, b, c, d, ee, f := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	g.logins = map[uuid.UUID]time.Time{
		b: time.Date(2025, 11, 4, 9, 0, 0, 0, cst),
		c: time.Date(2025, 11, 3, 23, 59, 0, 0, cst),
	}
	at := func(m time.Month, day, h, min int) time.Time { return time.Date(2026, m, day, h, min, 0, 0, cst) }
	ptr := func(t time.Time) *time.Time { return &t }
	endA, endB, endC, endD, endE, endF := at(2, 17, 12, 0), at(2, 18, 10, 0), at(2, 19, 8, 0), at(2, 19, 9, 0), at(2, 20, 15, 0), at(2, 22, 23, 30)
	g.periods = []subsvc.RenewalPeriod{
		{UserID: a, HasOrder: true, PeriodEnd: time.Date(2025, 12, 21, 23, 0, 0, 0, cst), RenewedAt: ptr(time.Date(2025, 12, 20, 0, 0, 0, 0, cst))},
		{UserID: a, HasOrder: true, PeriodEnd: endA, RenewedAt: ptr(endA.Add(14 * 24 * time.Hour))},
		{UserID: b, PeriodEnd: endB, RenewedAt: ptr(endB.Add(14*24*time.Hour + time.Minute))},
		{UserID: c, PeriodEnd: endC, RenewedAt: ptr(endC)},
		{UserID: d, PeriodEnd: endD, RenewedAt: ptr(endD)},
		{UserID: ee, HasOrder: true, PeriodEnd: endE},
		{UserID: f, HasOrder: true, PeriodEnd: endF, RenewedAt: ptr(endF.Add(-3 * 24 * time.Hour))},
		{UserID: f, HasOrder: true, PeriodEnd: at(2, 23, 0, 30)},
	}
	g.newBuys = map[uuid.UUID][]time.Time{
		b:  {endB.Add(-7 * 24 * time.Hour)},
		ee: {endE.Add(-7*24*time.Hour - time.Second), endE.Add(14*24*time.Hour + time.Second)},
	}
	got, err := e.svc.RenewalCohorts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Batches) != 12 || got.Batches[0].WeekStart != "2025-12-22" || got.Batches[11].WeekStart != "2026-03-09" {
		t.Fatalf("批次范围不对：%+v", got.Batches)
	}
	want := map[int]RenewalBatch{
		8: {WeekStart: "2026-02-16", Periods: 4, Renewed: 3, Observing: false},
		9: {WeekStart: "2026-02-23", Periods: 1, Renewed: 0, Observing: true},
	}
	for i, b := range got.Batches {
		w, ok := want[i]
		if !ok {
			w = RenewalBatch{WeekStart: b.WeekStart, Observing: i >= 9}
		}
		if b != w {
			t.Errorf("第 %d 批 = %+v，期望 %+v", i, b, w)
		}
	}
}

// 按来源看：按渠道标记与按邀请码各一遍；邀请码一维带上窗口内的打开次数，没人注册的码也列出来。
func TestSignupSources(t *testing.T) {
	e := newTestEnv()
	g := &e.ports.growth
	u1, u2, u3 := uuid.New(), uuid.New(), uuid.New()
	g.signups = []identitysvc.SignupWithSource{
		{UserID: u1, At: testNow.Add(-48 * time.Hour), Channel: "tg", InviteCode: "ABC"},
		{UserID: u2, At: testNow.Add(-23 * 24 * time.Hour), Channel: "tg"},
		{UserID: u3, At: testNow.Add(-18 * 24 * time.Hour), ReferrerHost: "google.com"},
	}
	g.paid = map[uuid.UUID]decimal.Decimal{u1: dec("100.00"), u3: dec("20.50")}
	g.visits = map[string]int64{"ABC": 5, "ZZZ": 2}

	got, err := e.svc.SignupSources(context.Background(), 30, SourceByChannel)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 2 || got.Rows[0].Key != "tg" || got.Rows[0].Signups != 2 || got.Rows[0].Paid != 1 || !got.Rows[0].Revenue30d.Equal(dec("100")) ||
		got.Rows[1].Key != "" || got.Rows[1].Signups != 1 || got.Rows[1].Paid != 1 || !got.Rows[1].Revenue30d.Equal(dec("20.5")) || got.Rows[0].Visits != 0 {
		t.Fatalf("按渠道 = %+v", got.Rows)
	}
	if got.Total.Signups != 3 || got.Total.Paid != 2 || !got.Total.Revenue30d.Equal(dec("120.5")) || got.Maturing != 3 {
		t.Fatalf("合计 = %+v，不满 30 天 %d", got.Total, got.Maturing)
	}

	got, err = e.svc.SignupSources(context.Background(), 30, SourceByInvite)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, r := range got.Rows {
		keys = append(keys, r.Key)
	}
	if len(got.Rows) != 3 || got.Rows[0].Key != "" || got.Rows[0].Signups != 2 ||
		got.Rows[1].Key != "ABC" || got.Rows[1].Signups != 1 || got.Rows[1].Visits != 5 ||
		got.Rows[2].Key != "ZZZ" || got.Rows[2].Signups != 0 || got.Rows[2].Visits != 2 || got.Total.Visits != 7 {
		t.Fatalf("按邀请码 = %v %+v", keys, got.Rows)
	}
	if _, err := e.svc.SignupSources(context.Background(), 30, "ip"); err == nil {
		t.Fatal("不认识的维度应当 422")
	}
}
