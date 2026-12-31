package service

import (
	"slices"
	"testing"

	"github.com/shopspring/decimal"
)

// LivePrices 只给生效中的、不是分销的订阅，各带自己买的那一档价。
func TestLivePricesPG(t *testing.T) {
	e := newEnv(t)
	ctx := e.txCtx()
	u := newUser(t, e, ctx)
	plan, version := newPlan(t, e, ctx)
	provision := func(price PriceSnapshot, reseller bool) Subscription {
		t.Helper()
		sub, err := e.svc.Provision(ctx, Provision{
			UserID: u, PlanID: plan, PlanVersionID: version, Price: price, Actor: Actor{Kind: ActorSystem}, Reseller: reseller,
		})
		if err != nil {
			t.Fatal(err)
		}
		return sub
	}

	if got, err := e.svc.LivePrices(ctx, u); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("没有订阅时 %v err=%v，期望空切片", got, err)
	}

	yearly := PriceSnapshot{Amount: decimal.RequireFromString("88.00"), Interval: "year", IntervalCount: 1}
	quarterly := PriceSnapshot{Amount: decimal.RequireFromString("27.00"), Interval: "month", IntervalCount: 3}
	provision(monthly(), false) // 10.00，按 1 个月
	provision(yearly, false)
	provision(quarterly, true) // 分销订阅：不算
	ended := provision(quarterly, false)
	e.exec(t, ctx, `UPDATE subscriptions SET current_period_start = now() - interval '100 days',
		current_period_end = now() - interval '40 days' WHERE id = ?`, ended.ID)

	got, err := e.svc.LivePrices(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	seen := make([]string, len(got))
	for i, p := range got {
		seen[i] = p.Interval + "×" + decimal.NewFromInt(int64(p.IntervalCount)).String() + " " + p.Amount.StringFixed(2)
	}
	slices.Sort(seen)
	if want := []string{"month×1 10.00", "year×1 88.00"}; !slices.Equal(seen, want) {
		t.Fatalf("得到 %v，期望 %v", seen, want)
	}
}
