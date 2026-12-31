package service

// 折扣额度（discount_quota.go）：跨边界那一单拆开算、整单只截一次分；分站拿货价同一个分配，能不能卖仍按平时拿货价判，
// 待付的分站单先占额度、付款超时关单就放回；按用量折算的销毁按实退比例还额度。期望值都按规则手算。

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestQuotaPoolPrice(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	cases := []struct {
		name      string
		slots     []quotaSlot
		list      string
		normal    int
		want      string
		wantTakes []string // 按池子顺序，每笔用了多少原价
	}{
		// 额度剩 4.00（5 折），平时 7 折：4 × 0.5 + 6 × 0.7 = 6.20
		{"跨边界拆开算", []quotaSlot{{a, 5000, dec("4.00")}}, "10.00", 3000, "6.20", []string{"4.00"}},
		// 3.33 × 0.5 + 6.67 × 0.8 = 1.665 + 5.336 = 7.001 → 7.00；各截一次会是 1.66 + 5.33 = 6.99
		{"整单只截一次分", []quotaSlot{{a, 5000, dec("3.33")}}, "10.00", 2000, "7.00", []string{"3.33"}},
		// 10.33 × 0.5 = 5.165 → 5.16
		{"额度够整单", []quotaSlot{{a, 5000, dec("100.00")}}, "10.33", 2000, "5.16", []string{"10.33"}},
		// 先用快到期的 6 折 3.00，再用 5 折：3 × 0.6 + 7 × 0.5 = 1.80 + 3.50 = 5.30
		{"两笔按顺序", []quotaSlot{{a, 4000, dec("3.00")}, {b, 5000, dec("100.00")}}, "10.00", 2000, "5.30", []string{"3.00", "7.00"}},
		// 用完的跳过，与没有额度逐分相同：9.99 × 0.85 = 8.4915 → 8.49
		{"用完回到平时折扣", []quotaSlot{{a, 5000, dec("0")}}, "9.99", 1500, "8.49", nil},
	}
	for _, c := range cases {
		p := &quotaPool{slots: append([]quotaSlot(nil), c.slots...)}
		got, a := p.price(dec(c.list), c.normal)
		takes := a.takes
		if !got.Equal(dec(c.want)) || len(takes) != len(c.wantTakes) {
			t.Fatalf("%s：单价 %s（期望 %s），用了 %d 笔", c.name, got, c.want, len(takes))
		}
		for i, w := range c.wantTakes {
			if !takes[i].list.Equal(dec(w)) {
				t.Fatalf("%s：第 %d 笔用了 %s，期望 %s", c.name, i+1, takes[i].list, w)
			}
		}
	}
	if got, a := (*quotaPool)(nil).price(dec("9.99"), 1500); !got.Equal(dec("8.49")) || a.takes != nil || !a.list.IsZero() {
		t.Fatalf("没有额度时就是 resellerPrice：%s", got)
	}
}

// mkQuota 记一笔额度（reseller 模块的表，这里只为造数据）。
func (e *env) mkQuota(t *testing.T, ctx context.Context, reseller uuid.UUID, bp int, amount string) DiscountQuota {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	e.mustExec(t, ctx, `INSERT INTO reseller_discount_quotas (id, reseller_id, discount_bp, amount, expires_at, created_by)
		VALUES (?, ?, ?, ?, now() + interval '7 days', ?)`, id, reseller, bp, amount, reseller)
	return DiscountQuota{ID: id, DiscountBP: bp, Amount: dec(amount)}
}

func (e *env) quotaUsed(t *testing.T, ctx context.Context, id uuid.UUID) decimal.Decimal {
	t.Helper()
	got, err := e.svc.DiscountQuotaUsages(ctx, []uuid.UUID{id})
	if err != nil {
		t.Fatal(err)
	}
	if u, ok := got[id]; ok {
		return u.Used
	}
	return decimal.Zero
}

func TestShopCostUsesQuota(t *testing.T) {
	e, ctx := newEnv(t)
	owner := e.mkUser(t, ctx)
	planID, _, priceID := e.mkPlan(t, ctx, 2000, "month")
	q := e.mkQuota(t, ctx, owner, 5000, "12.00")
	// 9 折额度比平时 8 折还贵：不用
	worse := e.mkQuota(t, ctx, owner, 1000, "50.00")
	in := ShopCheckout{Owner: owner, PlanID: planID, PriceID: priceID, Amount: dec("24.00"), DiscountBP: 2000, Quotas: []DiscountQuota{worse, q}}

	// 售价 15.00 低于平时拿货价 16.00：照样不卖（额度只压低记下的拿货价，不放宽能卖的档）
	low := in
	low.Amount = dec("15.00")
	if _, err := e.svc.PlaceShopOrder(ctx, low); !errors.Is(err, ErrShopPriceBelowCost) {
		t.Fatalf("低于平时拿货价应拒：%v", err)
	}

	// 拿货价 12 × 0.5 + 8 × 0.8 = 6.00 + 6.40 = 12.40（平时 16.00），利润 24.00 − 12.40 = 11.60
	got, err := e.svc.PlaceShopOrder(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "利润", got.Profit, dec("11.60"))
	if o := e.order(t, ctx, got.OrderID); o.ShopCost == nil || !o.ShopCost.Equal(dec("12.40")) || !o.TotalAmount.Equal(dec("24.00")) {
		t.Fatalf("拿货价应记 12.40、应付 24.00：%+v", o)
	}
	mustEq(t, "待付先占额度", e.quotaUsed(t, ctx, q.ID), dec("12.00"))
	mustEq(t, "更贵的额度不用", e.quotaUsed(t, ctx, worse.ID), dec("0"))

	// 额度占满时下一单按平时拿货价 16.00
	next, err := e.svc.PlaceShopOrder(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "额度占满后的利润", next.Profit, dec("8.00"))

	// 付款超时关单：额度放回，再下一单又按 12.40
	for _, id := range []uuid.UUID{got.OrderID, next.OrderID} {
		e.mustExec(t, ctx, `UPDATE orders SET expires_at = now() - interval '1 minute' WHERE id = ?`, id)
		e.mustExec(t, ctx, `UPDATE order_reservations SET expires_at = now() - interval '1 minute' WHERE order_id = ?`, id)
	}
	if st, err := e.svc.ExpireDue(ctx, 10); err != nil || st.Expired != 2 {
		t.Fatalf("应关掉 2 单：%+v %v", st, err)
	}
	mustEq(t, "关单后放回", e.quotaUsed(t, ctx, q.ID), dec("0"))
	again, err := e.svc.PlaceShopOrder(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "放回后的利润", again.Profit, dec("11.60"))
}

func TestDestroyReturnsQuotaByRefundRatio(t *testing.T) {
	e, ctx := newEnv(t)
	user := e.mkUser(t, ctx)
	planID, _, priceID := e.mkPlan(t, ctx, 3000, "month")
	e.giveBalance(t, ctx, user, 10000)
	q := e.mkQuota(t, ctx, user, 5000, "30.00")
	in := resellerBatch(user, planID, priceID, 1)
	in.Quotas = []DiscountQuota{q}
	opened, err := e.svc.OpenResellerBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	// 30 × 0.5 = 15.00（平时 8 折 24.00）
	mustEq(t, "实付", opened.Total, dec("15.00"))
	mustEq(t, "额度用完", e.quotaUsed(t, ctx, q.ID), dec("30.00"))

	// 已激活、用了一半：退款按用量折算 r，额度按 r ÷ 15.00 还，即 30.00 × r ÷ 15.00 = 2r
	sub := opened.SubscriptionIDs[0]
	e.mustExec(t, ctx, `UPDATE subscriptions SET activation_pending = false,
	                    current_period_start = now() - interval '15 days', current_period_end = now() + interval '15 days' WHERE id = ?`, sub)
	e.mustExec(t, ctx, `UPDATE quota_balances SET period_start = now() - interval '15 days', period_end = now() + interval '15 days' WHERE subscription_id = ?`, sub)
	refund, err := e.svc.DestroyReseller(ctx, user, sub, in.Actor)
	if err != nil {
		t.Fatal(err)
	}
	if refund.LessThan(dec("7.00")) || refund.GreaterThan(dec("7.50")) {
		t.Fatalf("用了一半应退 7.00–7.50：%s", refund)
	}
	mustEq(t, "按实退比例还", e.quotaUsed(t, ctx, q.ID), dec("30.00").Sub(refund.Mul(decimal.NewFromInt(2))))
	if _, err := e.svc.DestroyReseller(ctx, user, sub, in.Actor); err == nil {
		t.Fatal("重复销毁应拒绝")
	}
	mustEq(t, "重复销毁不再还", e.quotaUsed(t, ctx, q.ID), dec("30.00").Sub(refund.Mul(decimal.NewFromInt(2))))
	e.assertNoDrift(t, ctx)

}
