package service

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/google/uuid"
)

// 过期第 7 天那档召回改发带没续原因的那套；链接里的令牌点一下就记下，只记一次、先点的为准，改过的令牌、别的用途都记不了。
func TestChurnReasonFromRecallLink(t *testing.T) {
	e := newPG(t)
	e.st.siteURL = "https://panel.example.test/"
	dir, plans, subs := e.usePorts()
	uid := e.insertTestUser(t, dir)
	planID := uuid.MustParse("018f0000-0000-7000-8000-000000000040")
	subID := uuid.MustParse("018f0000-0000-7000-8000-000000000041")
	plans.plans = []catalogsvc.Plan{{ID: planID, Name: "月付", Kind: catalogsvc.KindSubscription, AllowRenewal: true}}
	end := scanFixedNow().Add(-8 * 24 * time.Hour)
	subs.expired[true] = []subsvc.NotifyCandidate{{SubscriptionID: subID, UserID: uid, PlanID: planID, PeriodEnd: end}}
	subs.byID = map[uuid.UUID]subsvc.Subscription{subID: {ID: subID, UserID: uid, PlanID: planID, PeriodEnd: end}}
	e.svc.now = scanFixedNow

	if n, err := e.svc.Scan(e.ctx); err != nil || n != 1 {
		t.Fatalf("scan %d %v", n, err)
	}
	items, _ := e.repo.ListInbox(e.ctx, uid, false, 5)
	if len(items) != 1 || items[0].TemplateCode != TemplateSubscriptionRecallSurvey {
		t.Fatalf("第 7 天应发带原因的召回：%+v", items)
	}
	pe := noticeOpenPayload(t, e, noticeClaimEmail(t, e))
	link := pe.Vars["reason_not_needed_url"]
	const prefix = "https://panel.example.test/?from=n-recall-7d#/reason?"
	if !strings.HasPrefix(link, prefix) {
		t.Fatalf("原因链接 %q", link)
	}
	q, err := url.ParseQuery(strings.TrimPrefix(link, prefix))
	if err != nil || q.Get("r") != ChurnNotNeeded {
		t.Fatalf("链接参数 %v %v", q, err)
	}
	tok := q.Get("t")

	// 改一个字符的令牌记不了
	bad := []byte(tok)
	if bad[3] == 'A' {
		bad[3] = 'B'
	} else {
		bad[3] = 'A'
	}
	if _, err := e.svc.RecordChurnReason(e.ctx, string(bad), ChurnNotNeeded); !errors.Is(err, ErrChurnLinkInvalid) {
		t.Fatalf("改过的令牌应拒：%v", err)
	}
	if _, err := e.svc.RecordChurnReason(e.ctx, tok, "other"); err == nil {
		t.Fatal("不在三种里的原因应拒")
	}

	a, err := e.svc.RecordChurnReason(e.ctx, tok, ChurnNotNeeded)
	if err != nil || !a.Recorded || a.Reason != ChurnNotNeeded || a.SubscriptionID != subID {
		t.Fatalf("记原因 %+v %v", a, err)
	}
	// 同一封里再点别的原因：不改，回先点的那个
	a2, err := e.svc.RecordChurnReason(e.ctx, tok, ChurnSwitched)
	if err != nil || a2.Recorded || a2.Reason != ChurnNotNeeded {
		t.Fatalf("第二次点 %+v %v", a2, err)
	}
	stats, err := e.svc.ChurnReasonStats(e.ctx)
	if err != nil || len(stats) != 3 {
		t.Fatalf("stats %+v %v", stats, err)
	}
	for _, st := range stats {
		want := int64(0)
		if st.Reason == ChurnNotNeeded {
			want = 1
		}
		if st.Total != want || st.Last30d != want {
			t.Fatalf("%s 次数 %+v", st.Reason, st)
		}
	}

	// 期末 90 天后链接失效
	e.svc.now = func() time.Time { return end.Add(churnLinkTTL + time.Minute) }
	if _, err := e.svc.RecordChurnReason(e.ctx, tok, ChurnNotNeeded); !errors.Is(err, ErrChurnLinkInvalid) {
		t.Fatalf("过期的链接应拒：%v", err)
	}
}
