package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	ledgersvc "github.com/aegispanel/aegis/internal/module/ledger/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
)

// mkImportedSub 照迁入订阅的样子造一份：0 元价格快照，最近一条开通事件带 import（迁入工具已删，线上还有这样的订阅；事件表只追加，补一条）。
func mkImportedSub(t *testing.T, e *env, ctx context.Context, user, plan, version uuid.UUID) subsvc.Subscription {
	t.Helper()
	sub, err := e.subs.Provision(ctx, subsvc.Provision{
		UserID: user, PlanID: plan, PlanVersionID: version,
		Price: subsvc.PriceSnapshot{Amount: decimal.Zero, Interval: "month", IntervalCount: 1}, Actor: subsvc.Actor{Kind: subsvc.ActorSystem},
	})
	if err != nil {
		t.Fatalf("迁入订阅: %v", err)
	}
	e.mustExec(t, ctx, `INSERT INTO subscription_events (subscription_id, event_type, to_status, actor_kind, payload) VALUES (?, 'activated', 'active', 'system', '{"import":"xboard"}')`, sub.ID)
	return sub
}

// 迁入的订阅没有订单、价格快照 0 元：换套餐的剩余价值按套餐当前月价估（月价 × 剩余天数 / 30 天），抵不完的退进余额。
// 周期 60 天用掉 15 天，月价 20 元 → 剩余 45 天 = 30 元；换成 10 元的套餐，应付 0、退 20 元。
func TestPlanChangeImportedSubscriptionCreditsByMonthlyPrice(t *testing.T) {
	e, ctx := newEnv(t)
	user := e.mkUser(t, ctx)
	planA, versionA, _ := e.mkPlan(t, ctx, 2000, "month")
	wall := time.Now().UTC().Truncate(time.Microsecond)
	end := wall.Add(60 * day)
	sub := mkImportedSub(t, e, ctx, user, planA, versionA)
	// 把周期定在 [wall, wall+60d)、时钟定在用掉 15 天那一刻，金额不随跑测时刻漂
	e.mustExec(t, ctx, `UPDATE subscriptions SET current_period_start = ?, current_period_end = ? WHERE id = ?`, wall, end, sub.ID)
	at := wall.Add(15 * day)
	e.svc.now = func() time.Time { return at }
	planB, _, priceB := e.mkPlan(t, ctx, 1000, "month")

	q, exp := e.changeQuote(t, ctx, user, sub.ID, planB)
	mustEq(t, "报价 credit", q.Credit, dec("30"))
	mustEq(t, "报价 total", q.Total, dec("0"))
	mustEq(t, "报价 refund", q.Refund, dec("20"))

	c, err := e.svc.CreatePlanChangeOrder(asUser(ctx, user), PlanChangeOrderInput{
		SubscriptionID: sub.ID, PlanID: planB, PriceID: priceB, Checkout: Checkout{Expect: exp},
	})
	if err != nil {
		t.Fatalf("换套餐下单: %v", err)
	}
	if c.Status != StatusFulfilled || c.Change == nil {
		t.Fatalf("结果 %+v", c)
	}
	mustEq(t, "BalanceRefund", c.Change.BalanceRefund, dec("20"))
	if n := e.txnCount(t, ctx, ledgersvc.KindPlanChangeRefund, c.OrderID); n != 1 {
		t.Fatalf("plan_change_refund %d 笔", n)
	}
	mustEq(t, "换后余额", e.balanceOf(t, ctx, user), dec("20"))
	e.assertNoDrift(t, ctx)
}

// 到期日在十年后的迁入订阅：最多按 365 天估成付费，超出的部分当赠送不折钱，否则会把几万元退进余额。
// 月价 20 元、用掉 15 天：付费 365 天剩 350 天，Value = 20 × 365 / 30 = 243.33，剩余价值 = 243.33 × 350 / 365 = 233.33。
func TestPlanChangeImportedSubscriptionCreditCapped(t *testing.T) {
	e, ctx := newEnv(t)
	user := e.mkUser(t, ctx)
	planA, versionA, _ := e.mkPlan(t, ctx, 2000, "month")
	wall := time.Now().UTC().Truncate(time.Microsecond)
	end := wall.Add(3650 * day)
	sub := mkImportedSub(t, e, ctx, user, planA, versionA)
	e.mustExec(t, ctx, `UPDATE subscriptions SET current_period_start = ?, current_period_end = ? WHERE id = ?`, wall, end, sub.ID)
	at := wall.Add(15 * day)
	e.svc.now = func() time.Time { return at }
	planB, _, _ := e.mkPlan(t, ctx, 1000, "month")

	q, _ := e.changeQuote(t, ctx, user, sub.ID, planB)
	mustEq(t, "报价 credit", q.Credit, dec("233.33"))
	mustEq(t, "报价 refund", q.Refund, dec("223.33"))
}
