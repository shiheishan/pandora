package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	"github.com/aegispanel/aegis/internal/module/order/model"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/money"
)

// 续费保持原价的验收用例（开发说明第 7 节）：原价 20、现价 25、保留 3 天。用例名里的 #N 是那张表的编号。
// order、subscription 读同一个真 settings，开关经 SetRenewalPrice 写进库。

// keepPrice 设续费保持原价（保留 3 天），order 接上真 settings。
func (e *env) keepPrice(t *testing.T, ctx context.Context, on bool) {
	t.Helper()
	e.svc.UseRenewalPrices(e.settings)
	if err := e.settings.SetRenewalPrice(ctx, settingssvc.RenewalPrice{KeepPrice: on, KeepDays: 3}); err != nil {
		t.Fatal(err)
	}
}

// reprice 照后台改价：归档旧价、建同周期的新价（价格行只追加）。
func (e *env) reprice(t *testing.T, ctx context.Context, planID, old uuid.UUID, cents int64) uuid.UUID {
	t.Helper()
	e.mustExec(t, ctx, `UPDATE prices SET status = 'archived', row_version = row_version + 1 WHERE id = ?`, old)
	var id uuid.UUID
	if err := e.row(ctx, `INSERT INTO prices (plan_id, plan_kind, unit_amount, billing_interval, interval_count)
		SELECT plan_id, plan_kind, ?, billing_interval, interval_count FROM prices WHERE id = ? RETURNING id`,
		money.FromCents(cents), old).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// endAt 把订阅的到期时间改到 at（订阅行的本期起点放在 30 天前）。
func (e *env) endAt(t *testing.T, ctx context.Context, subID uuid.UUID, at time.Time) {
	t.Helper()
	e.mustExec(t, ctx, `UPDATE subscriptions SET current_period_start = ?, current_period_end = ? WHERE id = ?`,
		at.Add(-30*24*time.Hour), at, subID)
}

// renewRow 取这份的续费报价里某个周期的那一档（每个时长只该有一档）。
func (e *env) renewRow(t *testing.T, ctx context.Context, user, subID uuid.UUID, coupon, interval string) Quote {
	t.Helper()
	res, err := e.svc.Quote(asUser(ctx, user), QuoteInput{Action: QuoteRenew, SubscriptionID: &subID, CouponCode: coupon})
	if err != nil {
		t.Fatalf("续费报价: %v", err)
	}
	var hit []Quote
	for _, q := range res.Quotes {
		if q.Interval == interval {
			hit = append(hit, q)
		}
	}
	if len(hit) != 1 {
		t.Fatalf("%s 应只有一档，得到 %d 档：%+v", interval, len(hit), res.Quotes)
	}
	return hit[0]
}

// renewPaid 以余额续一期（当场履约），返回订单。
func (e *env) renewPaid(t *testing.T, ctx context.Context, user, subID uuid.UUID, priceID *uuid.UUID, coupon string) model.Order {
	t.Helper()
	e.giveBalance(t, ctx, user, 100000)
	c, err := e.svc.CreateRenewalOrder(asUser(ctx, user), RenewalOrderInput{SubscriptionID: subID, PriceID: priceID,
		Checkout: Checkout{UseBalance: dec("1000"), CouponCode: coupon}})
	if err != nil {
		t.Fatalf("续费建单: %v", err)
	}
	o := e.order(t, ctx, c.OrderID)
	if o.Status != StatusFulfilled {
		t.Fatalf("余额付清的续费单应已履约，得到 %s", o.Status)
	}
	return o
}

// subPriceID 读订阅记着的原价 id。
func (e *env) subPriceID(t *testing.T, ctx context.Context, subID uuid.UUID) uuid.UUID {
	t.Helper()
	s, err := e.subs.Get(ctx, subID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Price.PriceID == nil {
		t.Fatal("订阅没有价格记录")
	}
	return *s.Price.PriceID
}

// keepFixture 是一个月付 20 元的套餐和一份月付 20 元的订阅；之后后台涨价到 25。
type keepFixture struct {
	user, plan, version, p20, p25 uuid.UUID
	sub                           subsvc.Subscription
	end                           time.Time
}

func (e *env) keepFixture(t *testing.T, ctx context.Context) keepFixture {
	t.Helper()
	var f keepFixture
	f.user = e.mkUser(t, ctx)
	f.plan, f.version, f.p20 = e.mkPlan(t, ctx, 2000, "month")
	f.sub = e.provision(t, ctx, f.user, f.plan, f.version, f.p20, 2000)
	f.end = time.Now().UTC().Truncate(time.Second).Add(10 * 24 * time.Hour)
	e.endAt(t, ctx, f.sub.ID, f.end)
	f.p25 = e.reprice(t, ctx, f.plan, f.p20, 2500)
	return f
}

// #1 新购按现价；#2 未到期续费按原价，报价同一时长只有一档并带划线价与保留截止；#17 归档价不能新购、不能换入。
func TestRenewalKeepNewAndOnTime(t *testing.T) {
	e, ctx := newEnv(t)
	e.keepPrice(t, ctx, true)
	f := e.keepFixture(t, ctx)
	e.at(f.end.Add(-24 * time.Hour))

	buyer := e.mkUser(t, ctx)
	if c := e.buyNew(t, ctx, buyer, f.plan, f.p25, Checkout{}); !c.Total.Equal(dec("25")) {
		t.Fatalf("#1 新购应 25，得到 %s", c.Total)
	}

	q := e.renewRow(t, ctx, f.user, f.sub.ID, "", "month")
	mustEq(t, "#2 报价", q.Total, dec("20"))
	if !q.KeptPrice || q.PriceID == nil || *q.PriceID != f.p20 || q.ListAmount == nil || !q.ListAmount.Equal(dec("25")) ||
		q.KeepUntil == nil || !q.KeepUntil.Equal(f.end.Add(72*time.Hour)) {
		t.Fatalf("#2 报价应按原价 20、划线 25、保留到到期后 72 小时：%+v", q)
	}
	c, err := e.svc.CreateRenewalOrder(asUser(ctx, f.user), RenewalOrderInput{SubscriptionID: f.sub.ID, PriceID: q.PriceID})
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "#2 续费单", c.Total, dec("20"))
	it, err := e.svc.repo.ItemsByOrders(ctx, []uuid.UUID{c.OrderID})
	if err != nil {
		t.Fatal(err)
	}
	if len(it) != 1 || it[0].PriceID == nil || *it[0].PriceID != f.p20 {
		t.Fatalf("#2 订单明细应记实际用的原价 %s：%+v", f.p20, it)
	}

	// #17：归档价 id 新购、换入都拒
	if _, err := e.svc.CreateNewOrder(asUser(ctx, e.mkUser(t, ctx)), NewOrderInput{PlanID: f.plan, PriceID: f.p20}); !errors.Is(err, catalogsvc.ErrPriceArchived) {
		t.Fatalf("#17 归档价新购应拒，得到 %v", err)
	}
	other := e.mkUser(t, ctx)
	oPlan, oVer, oPrice := e.mkPlan(t, ctx, 1000, "month")
	oSub := e.provision(t, ctx, other, oPlan, oVer, oPrice, 1000)
	if _, err := e.svc.CreatePlanChangeOrder(asUser(ctx, other), PlanChangeOrderInput{SubscriptionID: oSub.ID, PlanID: f.plan, PriceID: f.p20}); !errors.Is(err, catalogsvc.ErrPriceArchived) {
		t.Fatalf("#17 归档价换套餐应拒，得到 %v", err)
	}
}

// #3 到期后正好 72 小时建单按原价；#4 多 1 秒按现价（报价标 keep_lapsed）；#5 过了 30 天不能续；
// #20 报价后跨过截止：带着原价报价下单回 quote_changed；报价后后台又改价：拿旧的现价 id 下单回 price_gone。
func TestRenewalKeepDeadline(t *testing.T) {
	e, ctx := newEnv(t)
	e.keepPrice(t, ctx, true)
	f := e.keepFixture(t, ctx)
	end := time.Now().UTC().Truncate(time.Second).Add(-72 * time.Hour)
	e.endAt(t, ctx, f.sub.ID, end)

	e.at(end.Add(72 * time.Hour))
	q := e.renewRow(t, ctx, f.user, f.sub.ID, "", "month")
	if !q.Total.Equal(dec("20")) || !q.KeptPrice {
		t.Fatalf("#3 正好 72 小时应按原价 20：%+v", q)
	}
	res, err := e.svc.Quote(asUser(ctx, f.user), QuoteInput{Action: QuoteRenew, SubscriptionID: &f.sub.ID})
	if err != nil {
		t.Fatal(err)
	}
	expect := &Expect{AsOf: res.AsOf, Total: q.Total, BalanceApplied: q.WithoutBalance.Applied, Payable: q.WithoutBalance.Payable}

	// #20：同一份报价，1 秒后（过了截止）下单：金额变了，回 quote_changed，不悄悄按 25 收
	e.at(end.Add(72*time.Hour + time.Second))
	if _, err := e.svc.CreateRenewalOrder(asUser(ctx, f.user), RenewalOrderInput{SubscriptionID: f.sub.ID, PriceID: q.PriceID,
		Checkout: Checkout{Expect: expect}}); !errors.Is(err, ErrQuoteChanged) {
		t.Fatalf("#20 跨过截止应回 quote_changed，得到 %v", err)
	}
	q = e.renewRow(t, ctx, f.user, f.sub.ID, "", "month")
	if !q.Total.Equal(dec("25")) || q.KeptPrice || !q.KeepLapsed || q.KeepUntil == nil || !q.KeepUntil.Equal(end.Add(72*time.Hour)) {
		t.Fatalf("#4 多 1 秒应按现价 25 并标已过保留期：%+v", q)
	}

	// #20：报价后后台又改价（25 → 27），拿刚才的 25 下单：价格下架，回 price_gone，用户重新报价
	p27 := e.reprice(t, ctx, f.plan, f.p25, 2700)
	if _, err := e.svc.CreateRenewalOrder(asUser(ctx, f.user), RenewalOrderInput{SubscriptionID: f.sub.ID, PriceID: q.PriceID}); errs.As(err).Fields["reason"] != catalogsvc.ReasonPriceGone {
		t.Fatalf("#20 报价后改价应回 price_gone，得到 %v", err)
	}
	// #4：点名原价 id 过了截止也只按现价
	c, err := e.svc.CreateRenewalOrder(asUser(ctx, f.user), RenewalOrderInput{SubscriptionID: f.sub.ID, PriceID: &f.p20})
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "#4 过截止点名原价", c.Total, dec("27"))
	if it, _ := e.svc.repo.ItemsByOrders(ctx, []uuid.UUID{c.OrderID}); len(it) != 1 || *it[0].PriceID != p27 {
		t.Fatalf("#4 订单明细应是现价 %s", p27)
	}

	// #5：到期超过 30 天，不能续（与现在一致）：过期扫描已关窗（写 renewal_closed_at）
	late := e.provision(t, ctx, f.user, f.plan, f.version, f.p20, 2000)
	e.endAt(t, ctx, late.ID, end)
	e.mustExec(t, ctx, `UPDATE subscriptions SET status = 'expired', renewal_closed_at = ? WHERE id = ?`, end.Add(subsvc.RenewalWindow), late.ID)
	e.at(end.Add(subsvc.RenewalWindow + time.Second))
	if _, err := e.svc.CreateRenewalOrder(asUser(ctx, f.user), RenewalOrderInput{SubscriptionID: late.ID, PriceID: &f.p20}); !errors.Is(err, subsvc.ErrRenewalWindowClosed) {
		t.Fatalf("#5 过了 30 天应不能续，得到 %v", err)
	}
}

// #6 保留期内建单、过了 72 小时（订单未过期）才付款：按订单上的 20 入账，订阅仍记原价。
func TestRenewalKeepPaidAfterDeadline(t *testing.T) {
	e, ctx := newEnv(t)
	e.keepPrice(t, ctx, true)
	f := e.keepFixture(t, ctx)
	end := time.Now().UTC().Truncate(time.Second).Add(-72 * time.Hour)
	e.endAt(t, ctx, f.sub.ID, end)
	e.at(end.Add(72*time.Hour - time.Minute))
	c, err := e.svc.CreateRenewalOrder(asUser(ctx, f.user), RenewalOrderInput{SubscriptionID: f.sub.ID})
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "#6 建单", c.Total, dec("20"))

	e.at(end.Add(72*time.Hour + time.Minute))
	code := payCode()
	e.mkPayProvider(t, ctx, code)
	if ack := e.payAndNotify(t, ctx, f.user, c.OrderID, code, "pay-"+randHex(8)); !ackOK(ack) {
		t.Fatalf("回调未接受: %+v", ack)
	}
	o := e.order(t, ctx, c.OrderID)
	if o.Status != StatusFulfilled {
		t.Fatalf("#6 应已履约，得到 %s", o.Status)
	}
	mustEq(t, "#6 入账", o.PaidAmount, dec("20"))
	if got := e.subPriceID(t, ctx, f.sub.ID); got != f.p20 {
		t.Fatalf("#6 订阅应仍记原价 %s，得到 %s", f.p20, got)
	}
}

// #7 连续涨价 20 → 25 → 30、每次按时续费，始终 20；#13 用券那次便宜了也不改原价；
// #8 断了 5 天按 25 续，之后涨到 30 再按时续，25；#9 降到 15 续 15，再涨到 25 仍 15。
func TestRenewalKeepChains(t *testing.T) {
	e, ctx := newEnv(t)
	e.keepPrice(t, ctx, true)
	now := time.Now().UTC().Truncate(time.Second)
	e.at(now)

	// #7 与 #13
	f := e.keepFixture(t, ctx)
	o := e.renewPaid(t, ctx, f.user, f.sub.ID, nil, "")
	mustEq(t, "#7 第一次", o.TotalAmount, dec("20"))
	p30 := e.reprice(t, ctx, f.plan, f.p25, 3000)
	code := couponCode()
	e.mustExec(t, ctx, `INSERT INTO coupons (code, name, percent_off_bp) VALUES (?, '八折', 2000)`, code)
	o = e.renewPaid(t, ctx, f.user, f.sub.ID, &p30, code)
	mustEq(t, "#13 用券", o.TotalAmount, dec("16"))
	o = e.renewPaid(t, ctx, f.user, f.sub.ID, nil, "")
	mustEq(t, "#7 #13 再续不用券", o.TotalAmount, dec("20"))
	if got := e.subPriceID(t, ctx, f.sub.ID); got != f.p20 {
		t.Fatalf("#7 订阅应一直记原价 %s，得到 %s", f.p20, got)
	}

	// #8：断了 5 天按 25 续，25 成为新原价
	g := e.keepFixture(t, ctx)
	e.endAt(t, ctx, g.sub.ID, now.Add(-5*24*time.Hour))
	o = e.renewPaid(t, ctx, g.user, g.sub.ID, nil, "")
	mustEq(t, "#8 断 5 天", o.TotalAmount, dec("25"))
	if got := e.subPriceID(t, ctx, g.sub.ID); got != g.p25 {
		t.Fatalf("#8 按现价续后原价应是 %s，得到 %s", g.p25, got)
	}
	e.reprice(t, ctx, g.plan, g.p25, 3000)
	o = e.renewPaid(t, ctx, g.user, g.sub.ID, nil, "")
	mustEq(t, "#8 涨到 30 再按时续", o.TotalAmount, dec("25"))

	// #9：20 的订阅；现价降到 15（25 → 15）续 15，再涨到 25 续仍 15
	h := e.keepFixture(t, ctx)
	p15 := e.reprice(t, ctx, h.plan, h.p25, 1500)
	o = e.renewPaid(t, ctx, h.user, h.sub.ID, nil, "")
	mustEq(t, "#9 降价后", o.TotalAmount, dec("15"))
	if got := e.subPriceID(t, ctx, h.sub.ID); got != p15 {
		t.Fatalf("#9 取低按现价后原价应是 %s，得到 %s", p15, got)
	}
	e.reprice(t, ctx, h.plan, p15, 2500)
	o = e.renewPaid(t, ctx, h.user, h.sub.ID, nil, "")
	mustEq(t, "#9 再涨到 25", o.TotalAmount, dec("15"))
}

// #11 保留期内 8 折券 16；#12 过了保留期 8 折券 20；#14 满 25 可用的券用在 20 元的续费单上不可用并给出原因；#10 月付改年付按年付现价。
func TestRenewalKeepCouponsAndTiers(t *testing.T) {
	e, ctx := newEnv(t)
	e.keepPrice(t, ctx, true)
	f := e.keepFixture(t, ctx)
	var pYear uuid.UUID
	if err := e.row(ctx, `INSERT INTO prices (plan_id, plan_kind, unit_amount, billing_interval, interval_count) VALUES (?, 'subscription', 200, 'year', 1) RETURNING id`, f.plan).Scan(&pYear); err != nil {
		t.Fatal(err)
	}
	eight := couponCode()
	e.mustExec(t, ctx, `INSERT INTO coupons (code, name, percent_off_bp) VALUES (?, '八折', 2000)`, eight)
	over25 := couponCode()
	e.mustExec(t, ctx, `INSERT INTO coupons (code, name, amount_off, min_order_amount) VALUES (?, '满 25 减 5', 5, 25)`, over25)

	e.at(f.end.Add(48 * time.Hour))
	q := e.renewRow(t, ctx, f.user, f.sub.ID, eight, "month")
	mustEq(t, "#11 保留期内用 8 折券", q.Total, dec("16"))
	q = e.renewRow(t, ctx, f.user, f.sub.ID, over25, "month")
	if q.CouponError == nil || !q.Discount.IsZero() || !q.Total.Equal(dec("20")) {
		t.Fatalf("#14 满 25 的券用在 20 元上应不可用并给原因：%+v", q)
	}
	y := e.renewRow(t, ctx, f.user, f.sub.ID, "", "year")
	if !y.Total.Equal(dec("200")) || y.KeptPrice {
		t.Fatalf("#10 年付应按年付现价 200：%+v", y)
	}
	c, err := e.svc.CreateRenewalOrder(asUser(ctx, f.user), RenewalOrderInput{SubscriptionID: f.sub.ID, PriceID: &pYear})
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "#10 年付续费单", c.Total, dec("200"))
	if _, err := e.svc.Cancel(asUser(ctx, f.user), CancelInput{OrderID: c.OrderID}); err != nil {
		t.Fatal(err)
	}

	e.at(f.end.Add(73 * time.Hour))
	q = e.renewRow(t, ctx, f.user, f.sub.ID, eight, "month")
	mustEq(t, "#12 过了保留期用 8 折券", q.Total, dec("20"))
	q = e.renewRow(t, ctx, f.user, f.sub.ID, over25, "month")
	mustEq(t, "#12 过了保留期满 25 券可用", q.Total, dec("20"))
}

// #15 没有价格记录的订阅首次按现价 25，之后以 25 为原价；#16 别人这份的原价、别的归档价都不能拿来续；#18 该时长停售，保留期内按原价 20。
func TestRenewalKeepRecordsAndForeignPrices(t *testing.T) {
	e, ctx := newEnv(t)
	e.keepPrice(t, ctx, true)
	now := time.Now().UTC().Truncate(time.Second)
	e.at(now)
	f := e.keepFixture(t, ctx)

	// #15
	bare, err := e.subs.Provision(ctx, subsvc.Provision{
		UserID: f.user, PlanID: f.plan, PlanVersionID: f.version,
		Price: subsvc.PriceSnapshot{Amount: dec("18"), Interval: "month", IntervalCount: 1},
		Actor: subsvc.Actor{Kind: subsvc.ActorSystem},
	})
	if err != nil {
		t.Fatal(err)
	}
	o := e.renewPaid(t, ctx, f.user, bare.ID, &f.p25, "")
	mustEq(t, "#15 首次", o.TotalAmount, dec("25"))
	e.reprice(t, ctx, f.plan, f.p25, 3000)
	o = e.renewPaid(t, ctx, f.user, bare.ID, nil, "")
	mustEq(t, "#15 之后以 25 为原价", o.TotalAmount, dec("25"))

	// #16：别人那份记着的另一条归档价（同套餐 19 元）不能拿来续自己这份
	stranger := e.mkUser(t, ctx)
	var p19 uuid.UUID
	if err := e.row(ctx, `INSERT INTO prices (plan_id, plan_kind, unit_amount, billing_interval, interval_count, status) VALUES (?, 'subscription', 19, 'month', 1, 'archived') RETURNING id`, f.plan).Scan(&p19); err != nil {
		t.Fatal(err)
	}
	e.provision(t, ctx, stranger, f.plan, f.version, p19, 1900)
	xPlan, _, xPrice := e.mkPlan(t, ctx, 100, "month")
	xOld := e.reprice(t, ctx, xPlan, xPrice, 200)
	for name, id := range map[string]uuid.UUID{"别人的原价": p19, "别的套餐的归档价": xPrice, "别的套餐的现价": xOld} {
		if _, err := e.svc.CreateRenewalOrder(asUser(ctx, f.user), RenewalOrderInput{SubscriptionID: f.sub.ID, PriceID: &id}); errs.As(err).Fields["reason"] != catalogsvc.ReasonPriceGone {
			t.Fatalf("#16 %s应拒（price_gone），得到 %v", name, err)
		}
	}

	// #18：月付整个停售（现价也归档），保留期内仍按原价 20
	e.mustExec(t, ctx, `UPDATE prices SET status = 'archived', row_version = row_version + 1 WHERE plan_id = ? AND status = 'active'`, f.plan)
	q := e.renewRow(t, ctx, f.user, f.sub.ID, "", "month")
	if !q.Total.Equal(dec("20")) || !q.KeptPrice || q.ListAmount != nil {
		t.Fatalf("#18 停售的时长保留期内应按原价 20、没有划线价：%+v", q)
	}
	o = e.renewPaid(t, ctx, f.user, f.sub.ID, nil, "")
	mustEq(t, "#18 续费单", o.TotalAmount, dec("20"))
}

// #19 分销折扣 8 折、保留期内续费：报价与批量续费都是 16。
func TestRenewalKeepReseller(t *testing.T) {
	e, ctx := newEnv(t)
	e.keepPrice(t, ctx, true)
	user := e.mkUser(t, ctx)
	planID, _, p20 := e.mkPlan(t, ctx, 2000, "month")
	e.giveBalance(t, ctx, user, 100000)
	opened, err := e.svc.OpenResellerBatch(ctx, resellerBatch(user, planID, p20, 1))
	if err != nil {
		t.Fatal(err)
	}
	id := opened.SubscriptionIDs[0]
	now := time.Now().UTC().Truncate(time.Second)
	e.mustExec(t, ctx, `UPDATE subscriptions SET activation_pending = false WHERE id = ?`, id)
	e.endAt(t, ctx, id, now.Add(-24*time.Hour))
	e.reprice(t, ctx, planID, p20, 2500)
	e.at(now)

	in := ResellerRenewals{UserID: user, SubscriptionIDs: []uuid.UUID{id}, DiscountBP: 2000, Actor: Actor{Kind: ActorUser, ID: &user}}
	q, err := e.svc.QuoteResellerRenewal(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "#19 分销续费报价", q.Total, dec("16"))
	got, err := e.svc.RenewResellerBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "#19 分销续费", got.Total, dec("16"))
}

// #21 同一份订阅：用户端报价、「我的套餐」、后台开单预览、订单的续费价一致（到期提醒同一个取价，见 notify 的 renewPriceText 用例）。
func TestRenewalKeepSameEverywhere(t *testing.T) {
	e, ctx := newEnv(t)
	e.keepPrice(t, ctx, true)
	f := e.keepFixture(t, ctx)
	// 「我的套餐」按 subscription 自己的时钟（真实时间）判，这里让到期在 1 天前、仍在保留期内
	now := time.Now().UTC().Truncate(time.Second)
	e.endAt(t, ctx, f.sub.ID, now.Add(-24*time.Hour))
	e.at(now)

	q := e.renewRow(t, ctx, f.user, f.sub.ID, "", "month")
	mine, err := e.subs.MySubscriptions(asUser(ctx, f.user))
	if err != nil {
		t.Fatal(err)
	}
	var rp *subsvc.RenewalPrice
	for _, s := range mine.Subscriptions {
		if s.ID == f.sub.ID {
			rp = s.RenewalPrice
		}
	}
	if rp == nil || !rp.Available || rp.ID != f.p20 || !rp.UnitAmount.Equal(q.Total) || rp.KeepUntil == nil || !rp.KeepUntil.Equal(*q.KeepUntil) {
		t.Fatalf("「我的套餐」应是可续的原价 %s、截止与报价一致：%+v，报价 %+v", q.Total, rp, q)
	}

	admin := e.mkUser(t, ctx)
	pv, err := e.svc.ManualPreview(asAdmin(ctx, admin), ManualPreviewInput{UserID: f.user, PlanID: f.plan, PriceID: &f.p25, EntrySubscriptionID: &f.sub.ID})
	if err != nil {
		t.Fatal(err)
	}
	key := placementKey(PlacementRenew, &f.sub.ID)
	var renew *Placement
	for i := range pv.Options {
		if pv.Options[i].Key == key {
			renew = &pv.Options[i]
		}
	}
	if renew == nil || renew.Unavailable != "" || !renew.Due.Equal(q.Total) {
		t.Fatalf("后台预览续一期应可开、应付 %s：%+v", q.Total, renew)
	}
	c, err := e.svc.CreateManualOrder(asAdmin(ctx, admin), ManualOrderInput{UserID: f.user, PlanID: f.plan, PriceID: f.p25, Reason: manualReason,
		Settlement: SettlementPending, Target: &Choice{Kind: PlacementRenew, SubscriptionID: &f.sub.ID}})
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "后台续费单", c.Total, q.Total)
}

// #22 开关关着：与没有这项功能时一致——归档的原价不能续（price_gone），报价只有现价 25、不带保留字段。
func TestRenewalKeepSwitchOff(t *testing.T) {
	e, ctx := newEnv(t)
	e.keepPrice(t, ctx, true)
	e.keepPrice(t, ctx, false)
	f := e.keepFixture(t, ctx)
	e.at(f.end.Add(-time.Hour))

	q := e.renewRow(t, ctx, f.user, f.sub.ID, "", "month")
	if !q.Total.Equal(dec("25")) || *q.PriceID != f.p25 || q.KeptPrice || q.KeepUntil != nil || q.ListAmount != nil || q.KeepLapsed {
		t.Fatalf("#22 关着时报价应只有现价 25：%+v", q)
	}
	for name, in := range map[string]RenewalOrderInput{
		"点名原价":    {SubscriptionID: f.sub.ID, PriceID: &f.p20},
		"沿用原来的价格": {SubscriptionID: f.sub.ID},
	} {
		if _, err := e.svc.CreateRenewalOrder(asUser(ctx, f.user), in); errs.As(err).Fields["reason"] != catalogsvc.ReasonPriceGone {
			t.Fatalf("#22 %s：关着时应回 price_gone，得到 %v", name, err)
		}
	}
	mine, err := e.subs.MySubscriptions(asUser(ctx, f.user))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range mine.Subscriptions {
		if s.ID == f.sub.ID && (s.RenewalPrice == nil || s.RenewalPrice.Available || s.RenewalPrice.KeepUntil != nil) {
			t.Fatalf("#22 关着时原价应不可用：%+v", s.RenewalPrice)
		}
	}
	c, err := e.svc.CreateRenewalOrder(asUser(ctx, f.user), RenewalOrderInput{SubscriptionID: f.sub.ID, PriceID: &f.p25})
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "#22 关着按现价", c.Total, decimal.RequireFromString("25"))
}

// #21 后台按预览线下收了原价、提交时已过保留截止：建单金额变成现价，应回 quote_changed 整笔不建单不入账；
// 重新预览后按新金额提交才开得出来（审查 7df065c 的致命 1）。
// 要看整笔回滚，用真提交的环境；开关行写进了库，用完删掉，别的用例照缺省（关）。
func TestRenewalKeepManualOfflineAcrossDeadline(t *testing.T) {
	e, ctx := newCommitEnv(t)
	t.Cleanup(func() {
		e.mustExec(t, context.Background(), `DELETE FROM settings WHERE key IN ('renewal.keep_price', 'renewal.keep_days')`)
	})
	e.keepPrice(t, ctx, true)
	f := e.keepFixture(t, ctx)
	until := f.end.Add(3 * 24 * time.Hour)
	admin := e.mkUser(t, ctx)
	target := &Choice{Kind: PlacementRenew, SubscriptionID: &f.sub.ID}
	due := func() decimal.Decimal {
		t.Helper()
		pv, err := e.svc.ManualPreview(asAdmin(ctx, admin), ManualPreviewInput{UserID: f.user, PlanID: f.plan, PriceID: &f.p25, EntrySubscriptionID: &f.sub.ID})
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range pv.Options {
			if o.Key == placementKey(PlacementRenew, &f.sub.ID) {
				return o.Due
			}
		}
		t.Fatal("预览里没有续一期")
		return decimal.Zero
	}
	offline := func(ref string, expect decimal.Decimal) (Created, error) {
		return e.svc.CreateManualOrder(asAdmin(ctx, admin), ManualOrderInput{UserID: f.user, PlanID: f.plan, PriceID: f.p25, Reason: manualReason,
			Settlement: SettlementOffline, Reference: ref, Target: target, ExpectDue: &expect})
	}
	orders := func() int {
		t.Helper()
		var n int
		if err := e.row(ctx, `SELECT count(*) FROM orders WHERE user_id = ? AND kind = 'renewal'`, f.user).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	e.at(until.Add(-time.Second))
	before := orders()
	seen := due()
	mustEq(t, "截止前预览按原价", seen, dec("20"))
	e.at(until.Add(time.Second))
	if _, err := offline("BANK-KEEP-1", seen); !errors.Is(err, ErrQuoteChanged) {
		t.Fatalf("过了截止按预览金额提交应回 quote_changed，得到 %v", err)
	}
	if n := orders(); n != before {
		t.Fatalf("回 quote_changed 时不该多出续费单：前 %d 张、后 %d 张", before, n)
	}
	again := due()
	mustEq(t, "截止后重新预览按现价", again, dec("25"))
	c, err := offline("BANK-KEEP-2", again)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "按新预览提交", c.Total, dec("25"))
	if o := e.order(t, ctx, c.OrderID); o.Status != StatusFulfilled {
		t.Fatalf("线下收款的续费单应已履约，得到 %s", o.Status)
	}
}
