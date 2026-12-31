package service

// 每月阶梯（discount_quota.go 的 MonthlyTier）：跨门槛那一单拆开算、整单只截一次分，额度先用且算进累计，一批里前一份推进后一份的累计；
// 开关关着（Tier 为 nil）不写累计表；换月从零数；销毁按实退比例扣回累计。期望值都按规则手算。

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestMonthlyTierPrice(t *testing.T) {
	q := uuid.New()
	cases := []struct {
		name     string
		slots    []quotaSlot
		used     string
		bp       int
		list     string
		normal   int
		want     string
		wantTier string
		wantUsed string
	}{
		// 门槛 9300，还差 5：5 × 0.7 + 5 × 0.5 = 6.00
		{"跨门槛拆开算", nil, "9295.00", 5000, "10.00", 3000, "6.00", "5.00", "9305.00"},
		// 已过门槛：10.33 × 0.5 = 5.165 → 5.16
		{"过了门槛整单阶梯", nil, "9300.00", 5000, "10.33", 3000, "5.16", "10.33", "9310.33"},
		// 还差 10.01，整单在门槛内：与 resellerPrice 逐分相同 7.00
		{"没到门槛按平时", nil, "9289.99", 5000, "10.00", 3000, "7.00", "0", "9299.99"},
		// 1.11 × 0.8 + 8.89 × 0.5 = 0.888 + 4.445 = 5.333 → 5.33；各截一次会是 0.88 + 4.44 = 5.32
		{"整单只截一次分", nil, "9298.89", 5000, "10.00", 2000, "5.33", "8.89", "9308.89"},
		// 额度 3（6 折）先用，累计推到 9298，还差 2：3 × 0.6 + 2 × 0.7 + 5 × 0.5 = 1.80 + 1.40 + 2.50 = 5.70
		{"额度先用且算进累计", []quotaSlot{{q, 4000, dec("3.00")}}, "9295.00", 5000, "10.00", 3000, "5.70", "5.00", "9305.00"},
		// 阶梯不比平时优惠（bp 0）：只记原价，价与 resellerPrice 相同
		{"阶梯不用只记累计", nil, "9999.00", 0, "10.00", 3000, "7.00", "0", "10009.00"},
	}
	for _, c := range cases {
		p := &quotaPool{slots: append([]quotaSlot(nil), c.slots...), month: &monthSlot{used: dec(c.used), threshold: dec("9300.00"), bp: c.bp}}
		got, a := p.price(dec(c.list), c.normal)
		mustEq(t, c.name+"：单价", got, dec(c.want))
		mustEq(t, c.name+"：阶梯原价", a.tierList, dec(c.wantTier))
		mustEq(t, c.name+"：记的原价", a.list, dec(c.list))
		mustEq(t, c.name+"：累计", p.month.used, dec(c.wantUsed))
		if a.tierList.IsPositive() != (a.tierBP == c.bp && c.bp > 0) {
			t.Fatalf("%s：阶梯折扣快照 %d", c.name, a.tierBP)
		}
	}

	// 一批两份共用一个池：第一份跨门槛（6.00），第二份整单阶梯（5.00）
	p := &quotaPool{month: &monthSlot{used: dec("9295.00"), threshold: dec("9300.00"), bp: 5000}}
	first, _ := p.price(dec("10.00"), 3000)
	second, _ := p.price(dec("10.00"), 3000)
	mustEq(t, "一批第一份", first, dec("6.00"))
	mustEq(t, "一批第二份", second, dec("5.00"))
}

func (e *env) monthAmount(t *testing.T, ctx context.Context, user uuid.UUID, since time.Time) decimal.Decimal {
	t.Helper()
	got, err := e.svc.ResellerMonthAmount(ctx, user, since)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestMonthlyTierOpenRenewDestroy(t *testing.T) {
	e, ctx := newEnv(t)
	user := e.mkUser(t, ctx)
	planID, _, priceID := e.mkPlan(t, ctx, 3000, "month")
	e.giveBalance(t, ctx, user, 100000)

	// 开关关着（Tier 为 nil）：8 折 24.00，什么都不记
	off, err := e.svc.OpenResellerBatch(ctx, resellerBatch(user, planID, priceID, 1))
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "关着的实扣", off.Total, dec("24.00"))
	if n := e.count(t, ctx, `SELECT count(*) FROM order_reseller_list_amounts WHERE user_id = ?`, user); n != 0 {
		t.Fatalf("关着时不应写累计表：%d 行", n)
	}

	// 门槛 50、5 折：第一份 30 在门槛内 24.00；第二份累计 30、还差 20：20 × 0.8 + 10 × 0.5 = 21.00
	start := time.Now().Add(-time.Hour)
	tier := &MonthlyTier{Start: start, At: time.Now(), Threshold: dec("50.00"), DiscountBP: 5000}
	in := resellerBatch(user, planID, priceID, 2)
	in.Tier = tier
	opened, err := e.svc.OpenResellerBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "跨门槛的一批", opened.Total, dec("45.00"))
	mustEq(t, "平时单价", opened.UnitPrice, dec("24.00"))
	mustEq(t, "本月累计", e.monthAmount(t, ctx, user, start), dec("60.00"))
	mustEq(t, "按阶梯算的原价", dec(e.strCol(t, ctx, `SELECT sum(tier_amount) FROM order_reseller_list_amounts WHERE user_id = ? AND tier_bp = 5000`, user)), dec("10.00"))

	// 续费报价与实续同一个池：已过门槛，30 × 0.5 = 15.00
	renew := ResellerRenewals{UserID: user, SubscriptionIDs: opened.SubscriptionIDs[:1], DiscountBP: 2000, Tier: tier, Actor: in.Actor}
	quote, err := e.svc.QuoteResellerRenewal(ctx, renew)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "续费报价", quote.Total, dec("15.00"))
	renewed, err := e.svc.RenewResellerBatch(ctx, renew)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "续费实扣", renewed.Total, dec("15.00"))
	mustEq(t, "续费后累计", e.monthAmount(t, ctx, user, start), dec("90.00"))

	// 换月：从新的月初数，累计 0，又按平时 24.00
	next := *tier
	next.Start = time.Now()
	next.At = next.Start
	in2 := resellerBatch(user, planID, priceID, 1)
	in2.Tier = &next
	got, err := e.svc.OpenResellerBatch(ctx, in2)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "换月后按平时", got.Total, dec("24.00"))

	mustEq(t, "销毁前累计", e.monthAmount(t, ctx, user, start), dec("120.00"))

	// 销毁第二份（待激活、全额退 21.00）：它这期只有开通那一单，累计扣回整单原价 30
	refund, err := e.svc.DestroyReseller(ctx, user, opened.SubscriptionIDs[1], in.Actor)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "全额退", refund, dec("21.00"))
	mustEq(t, "销毁后累计", e.monthAmount(t, ctx, user, start), dec("90.00"))
	e.assertNoDrift(t, ctx)
}

// 月底零点前后的一批单：按定价那一刻（At）所在的月定价，累计也记进那个月，不随写库时刻跑到下个月。
func TestMonthlyTierRecordsPricingMonth(t *testing.T) {
	e, ctx := newEnv(t)
	user := e.mkUser(t, ctx)
	planID, _, priceID := e.mkPlan(t, ctx, 3000, "month")
	e.giveBalance(t, ctx, user, 100000)
	// 上个月从 2 小时前开始、定价在 90 分钟前；这个月从 1 小时前开始
	last, at, this := time.Now().Add(-2*time.Hour), time.Now().Add(-90*time.Minute), time.Now().Add(-time.Hour)
	in := resellerBatch(user, planID, priceID, 2)
	in.Tier = &MonthlyTier{Start: last, At: at, Threshold: dec("30.00"), DiscountBP: 5000}
	got, err := e.svc.OpenResellerBatch(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	// 第一份到门槛 24.00，第二份整单阶梯 15.00
	mustEq(t, "按上个月定价", got.Total, dec("39.00"))
	mustEq(t, "累计记进上个月", e.monthAmount(t, ctx, user, last), dec("60.00"))
	mustEq(t, "这个月没有", e.monthAmount(t, ctx, user, this), dec("0"))
}

func TestShopCostUsesMonthlyTier(t *testing.T) {
	e, ctx := newEnv(t)
	owner := e.mkUser(t, ctx)
	planID, _, priceID := e.mkPlan(t, ctx, 2000, "month")
	start := time.Now().Add(-time.Hour)
	in := ShopCheckout{Owner: owner, PlanID: planID, PriceID: priceID, Amount: dec("24.00"), DiscountBP: 2000,
		Tier: &MonthlyTier{Start: start, At: time.Now(), Threshold: dec("10.00"), DiscountBP: 5000}}

	// 拿货价 10 × 0.8 + 10 × 0.5 = 13.00（平时 16.00），利润 24.00 − 13.00 = 11.00；待付的分站单先算进累计
	got, err := e.svc.PlaceShopOrder(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "利润", got.Profit, dec("11.00"))
	mustEq(t, "待付先算进累计", e.monthAmount(t, ctx, owner, start), dec("20.00"))

	// 付款超时关单：累计放回，下一单又跨门槛 13.00
	e.mustExec(t, ctx, `UPDATE orders SET expires_at = now() - interval '1 minute' WHERE id = ?`, got.OrderID)
	e.mustExec(t, ctx, `UPDATE order_reservations SET expires_at = now() - interval '1 minute' WHERE order_id = ?`, got.OrderID)
	if st, err := e.svc.ExpireDue(ctx, 10); err != nil || st.Expired != 1 {
		t.Fatalf("应关掉 1 单：%+v %v", st, err)
	}
	mustEq(t, "关单后放回", e.monthAmount(t, ctx, owner, start), dec("0"))
	again, err := e.svc.PlaceShopOrder(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	mustEq(t, "放回后的利润", again.Profit, dec("11.00"))
}
