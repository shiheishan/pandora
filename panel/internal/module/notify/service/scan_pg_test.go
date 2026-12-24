package service

import (
	"fmt"
	"strings"
	"testing"
	"time"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	ordersvc "github.com/aegispanel/aegis/internal/module/order/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func scanFixedNow() time.Time {
	return time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
}

func TestScanExpiringWritesInboxAndEmail(t *testing.T) {
	e := newPG(t)
	e.st.siteURL = "https://panel.example.test/"
	e.st.site.Timezone = "Asia/Shanghai"
	dir, plans, subs := e.usePorts()
	uid := e.insertTestUser(t, dir)
	uidClosed := e.insertTestUser(t, dir)
	planID := uuid.MustParse("018f0000-0000-7000-8000-000000000001")
	subID := uuid.MustParse("018f0000-0000-7000-8000-000000000002")
	closedPlan := uuid.MustParse("018f0000-0000-7000-8000-000000000003")
	closedSub := uuid.MustParse("018f0000-0000-7000-8000-000000000004")
	plans.plans = []catalogsvc.Plan{
		{ID: planID, Name: "基础套餐", Kind: catalogsvc.KindSubscription, AllowRenewal: true},
		{ID: closedPlan, Name: "年卡", Kind: catalogsvc.KindSubscription, AllowRenewal: false},
	}
	// 这一份原来的月付档已改价归档：续费页默认选同样长的在售档（15 元），不是归档的 12 元、也不是最短以外的季付
	oldPrice := uuid.MustParse("018f0000-0000-7000-8000-0000000000a0")
	plans.prices = []catalogsvc.Price{
		{ID: oldPrice, PlanID: planID, UnitAmount: decimal.RequireFromString("12"), BillingInterval: "month", IntervalCount: 1, Status: catalogsvc.PriceArchived},
		{ID: uuid.New(), PlanID: planID, UnitAmount: decimal.RequireFromString("40"), BillingInterval: "month", IntervalCount: 3, Status: catalogsvc.PriceActive},
		{ID: uuid.New(), PlanID: planID, UnitAmount: decimal.RequireFromString("15"), BillingInterval: "month", IntervalCount: 1, Status: catalogsvc.PriceActive},
	}
	periodEnd := time.Date(2026, 6, 12, 12, 0, 0, 0, time.UTC)
	subs.expiring = []subsvc.NotifyCandidate{
		{SubscriptionID: subID, UserID: uid, PlanID: planID, PriceID: &oldPrice, PeriodEnd: periodEnd},
		{SubscriptionID: closedSub, UserID: uidClosed, PlanID: closedPlan, PeriodEnd: periodEnd},
	}
	e.svc.now = scanFixedNow

	n, err := e.svc.Scan(e.ctx)
	if err != nil || n != 2 {
		t.Fatalf("scan %d %v", n, err)
	}
	items, err := e.repo.ListInbox(e.ctx, uid, false, 5)
	if err != nil || len(items) != 1 {
		t.Fatalf("inbox %v", err)
	}
	it := items[0]
	if it.TemplateCode != TemplateSubscriptionExpiring || !strings.Contains(it.Body, "基础套餐") ||
		!strings.Contains(it.Body, "15.00 元（月付）") || !strings.Contains(it.Body, "2026-07-12 20:00") {
		t.Fatalf("inbox %+v", it)
	}
	if it.Target == nil || *it.Target != "/checkout?renew="+subID.String() {
		t.Fatalf("站内信应点开到这一份的续费页：%v", it.Target)
	}
	ds, err := e.repo.ClaimDeliveries(e.ctx, ChannelEmail, 10, time.Minute, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var pe, pc deliveryPayload
	for _, d := range ds {
		if d.UserID != nil && *d.UserID == uid {
			pe = noticeOpenPayload(t, e, d)
		}
		if d.UserID != nil && *d.UserID == uidClosed {
			pc = noticeOpenPayload(t, e, d)
		}
	}
	// 链接带「哪一种信」的来源标记，在 # 前面（用户端落地时读）；到期前按档位分，能续与不能续分开
	if pc.Vars["plans_url"] != "https://panel.example.test/?from=n-ending-3d#/plans" {
		t.Fatalf("不能续的选购链接 %q", pc.Vars["plans_url"])
	}
	if pe.Vars["plan"] != "基础套餐" || pe.Vars["days"] != "2" ||
		pe.Vars["renew_url"] != "https://panel.example.test/?from=n-expiring-3d#/checkout?renew="+subID.String() ||
		pe.Vars["renew_price"] != "15.00 元（月付）" || pe.Vars["renew_deadline"] != "2026-07-12 20:00" {
		t.Fatalf("email vars %+v", pe.Vars)
	}

	// 停止续费的套餐不写「记得续费」，改发指去选购的那套
	closed, err := e.repo.ListInbox(e.ctx, uidClosed, false, 5)
	if err != nil || len(closed) != 1 {
		t.Fatalf("closed inbox %v", err)
	}
	if closed[0].TemplateCode != TemplateSubscriptionEnding || strings.Contains(closed[0].Body, "续费 ") ||
		closed[0].Target == nil || *closed[0].Target != "/plans" {
		t.Fatalf("closed %+v", closed[0])
	}

	n2, err := e.svc.Scan(e.ctx)
	if err != nil || n2 != 0 {
		t.Fatalf("second scan %d %v", n2, err)
	}
	if noticeCountInbox(t, e, uid) != 1 {
		t.Fatal("不应重复写")
	}
}

func TestScanOrderPaid(t *testing.T) {
	e := newPG(t)
	dir, plans, subs := e.usePorts()
	uid := e.insertTestUser(t, dir)
	planID := uuid.MustParse("018f0000-0000-7000-8000-000000000011")
	subID := uuid.MustParse("018f0000-0000-7000-8000-000000000012")
	orderID := uuid.MustParse("018f0000-0000-7000-8000-000000000013")
	plans.plans = []catalogsvc.Plan{{ID: planID, Name: "进阶套餐"}}
	subs.byID = map[uuid.UUID]subsvc.Subscription{subID: {ID: subID, UserID: uid, PlanID: planID,
		PeriodEnd: time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)}}
	paidAt := scanFixedNow().Add(-10 * time.Minute)
	subs.paid = []ordersvc.PaidNotice{
		// 早于首次回看窗口的老订单不补发
		{OrderID: uuid.MustParse("018f0000-0000-7000-8000-000000000010"), UserID: uid, OrderNo: "PD-OLD",
			SubscriptionID: subID, FulfilledAt: scanFixedNow().Add(-3 * time.Hour)},
		{OrderID: orderID, UserID: uid, OrderNo: "PD20260601001", SubscriptionID: subID, FulfilledAt: paidAt},
	}
	e.svc.now = scanFixedNow

	if n, err := e.svc.Scan(e.ctx); err != nil || n != 1 {
		t.Fatalf("scan %d %v", n, err)
	}
	items, err := e.repo.ListInbox(e.ctx, uid, false, 5)
	if err != nil || len(items) != 1 {
		t.Fatalf("inbox %d %v", len(items), err)
	}
	if items[0].TemplateCode != TemplateOrderPaid || !strings.Contains(items[0].Body, "PD20260601001") ||
		!strings.Contains(items[0].Body, "进阶套餐") {
		t.Fatalf("inbox %+v", items[0])
	}
	if n, err := e.svc.Scan(e.ctx); err != nil || n != 0 {
		t.Fatalf("second scan must dedupe per order: %d %v", n, err)
	}
	// 游标已推进：之后履约的单照写，前面的不再重读
	subs.paid = append(subs.paid, ordersvc.PaidNotice{OrderID: uuid.MustParse("018f0000-0000-7000-8000-000000000014"),
		UserID: uid, OrderNo: "PD20260601002", SubscriptionID: subID, FulfilledAt: paidAt.Add(time.Minute)})
	if n, err := e.svc.Scan(e.ctx); err != nil || n != 1 {
		t.Fatalf("scan after cursor %d %v", n, err)
	}
	var at time.Time
	if err := e.scan(e.ctx, &at, `SELECT last_at FROM notify_scan_cursors WHERE name = 'order_paid'`); err != nil ||
		!at.Equal(paidAt.Add(time.Minute)) {
		t.Fatalf("cursor at %v err %v", at, err)
	}
	if noticeCountInbox(t, e, uid) != 2 {
		t.Fatal("old order must not be notified, the two new ones once each")
	}
}

func TestScanExpiredAndRecall(t *testing.T) {
	e := newPG(t)
	dir, plans, subs := e.usePorts()
	uidExp := e.insertTestUser(t, dir)
	uidRecall := e.insertTestUser(t, dir)
	uidOneTime := e.insertTestUser(t, dir)
	planID := uuid.MustParse("018f0000-0000-7000-8000-000000000010")
	oneTime := uuid.MustParse("018f0000-0000-7000-8000-00000000001a")
	plans.plans = []catalogsvc.Plan{
		{ID: planID, Name: "月付", Kind: catalogsvc.KindSubscription, AllowRenewal: true},
		{ID: oneTime, Name: "200G 流量包", Kind: catalogsvc.KindOneTime},
	}
	now := scanFixedNow()
	subs.expired[false] = []subsvc.NotifyCandidate{{
		SubscriptionID: uuid.New(),
		UserID:         uidExp,
		PlanID:         planID,
		PeriodEnd:      now.Add(-2 * time.Hour),
	}}
	subs.expired[true] = []subsvc.NotifyCandidate{{
		SubscriptionID: uuid.New(),
		UserID:         uidRecall,
		PlanID:         planID,
		PeriodEnd:      now.Add(-48 * time.Hour),
	}, {
		// 一次性套餐不能续费：不发召回
		SubscriptionID: uuid.New(),
		UserID:         uidOneTime,
		PlanID:         oneTime,
		PeriodEnd:      now.Add(-48 * time.Hour),
	}}
	e.svc.now = scanFixedNow

	n, err := e.svc.Scan(e.ctx)
	if err != nil || n != 2 {
		t.Fatalf("scan %d %v", n, err)
	}
	if noticeCountInbox(t, e, uidOneTime) != 0 {
		t.Fatal("不能续费的不发召回")
	}
	if noticeCountInbox(t, e, uidExp) != 1 {
		t.Fatal("过期应有站内信")
	}
	if noticeCountInbox(t, e, uidRecall) != 1 {
		t.Fatal("召回应有站内信")
	}
	items, _ := e.repo.ListInbox(e.ctx, uidRecall, false, 5)
	if len(items) != 1 || items[0].TemplateCode != TemplateSubscriptionRecall {
		t.Fatalf("recall %+v", items)
	}
}

func TestScanQuota96Only95Tier(t *testing.T) {
	e := newPG(t)
	dir, plans, subs := e.usePorts()
	uid := e.insertTestUser(t, dir)
	planID := uuid.MustParse("018f0000-0000-7000-8000-000000000020")
	plans.plans = []catalogsvc.Plan{{ID: planID, Name: "按量套餐"}}
	subs.quota = []subsvc.QuotaNotice{{
		SubscriptionID: uuid.New(),
		UserID:         uid,
		PlanID:         planID,
		Consumed:       96,
		Total:          100,
		PeriodStart:    time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
	}}
	e.svc.now = scanFixedNow

	n, err := e.svc.Scan(e.ctx)
	if err != nil || n != 1 {
		t.Fatalf("scan %d %v", n, err)
	}
	items, _ := e.repo.ListInbox(e.ctx, uid, false, 5)
	if len(items) != 1 || !strings.Contains(items[0].Body, "95%") {
		t.Fatalf("应只发 95 档: %+v", items[0])
	}
}

func TestScanExpiringWindowArgs(t *testing.T) {
	e := newPG(t)
	_, _, subs := e.usePorts()
	now := scanFixedNow()
	e.svc.now = func() time.Time { return now }

	_, err := e.svc.Scan(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(subs.expiringCalls) < 3 {
		t.Fatalf("expiring 应调 3 次窗口，得 %d", len(subs.expiringCalls))
	}
	wantAfter := now.AddDate(0, 0, 1)
	wantUntil := now.AddDate(0, 0, 3)
	for _, call := range subs.expiringCalls {
		if call[0].Equal(wantAfter) && call[1].Equal(wantUntil) {
			return
		}
	}
	t.Fatalf("缺 3 天窗口 after=%v until=%v，calls=%v", wantAfter, wantUntil, subs.expiringCalls)
}

// 召回按 recallDays 分档：过期 8 天落在第 7 天那档、15 天落在第 14 天、28 天落在第 27 天，各写一次。
func TestScanRecallDays(t *testing.T) {
	e := newPG(t)
	dir, plans, subs := e.usePorts()
	planID := uuid.MustParse("018f0000-0000-7000-8000-000000000030")
	plans.plans = []catalogsvc.Plan{{ID: planID, Name: "月付", Kind: catalogsvc.KindSubscription, AllowRenewal: true}}
	now := scanFixedNow()
	want := map[uuid.UUID]string{}
	for _, c := range []struct {
		ago   time.Duration
		label string
	}{{8 * 24 * time.Hour, "7d"}, {15 * 24 * time.Hour, "14d"}, {28 * 24 * time.Hour, "27d"}} {
		id := uuid.New()
		end := now.Add(-c.ago)
		subs.expired[true] = append(subs.expired[true], subsvc.NotifyCandidate{SubscriptionID: id, UserID: e.insertTestUser(t, dir), PlanID: planID, PeriodEnd: end})
		want[id] = fmt.Sprintf("recall:%s:%s:%d", id, c.label, end.Unix())
	}
	e.svc.now = scanFixedNow
	if n, err := e.svc.Scan(e.ctx); err != nil || n != 3 {
		t.Fatalf("scan %d %v", n, err)
	}
	for id, key := range want {
		var got []string
		if err := e.scan(e.ctx, &got, `SELECT dedupe_key FROM notification_events WHERE dedupe_key LIKE ?`, "recall:"+id.String()+":%"); err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0] != key {
			t.Fatalf("%s 的召回键 %v，应为 %s", id, got, key)
		}
	}
}
