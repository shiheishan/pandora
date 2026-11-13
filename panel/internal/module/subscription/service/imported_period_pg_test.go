package service

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// 本周期是不是迁入开通的：迁入的订阅是；普通开通的不是；迁入后过期又被礼品卡救回（周期重起）的不是。
func TestImportedPeriodsPG(t *testing.T) {
	e := newEnv(t)
	ctx := e.txCtx()
	user := newUser(t, e, ctx)
	planID, versionID := newPlan(t, e, ctx, quotaSpec{MetricTraffic, PeriodCycle, i64(100 * gib)})

	// 迁入工具已删，线上还有迁入开的订阅：照它的样子开一份 0 元订阅，补一条带 import 的开通事件（事件表只追加，判定看最近一条）
	imported, err := e.svc.Provision(ctx, Provision{
		UserID: user, PlanID: planID, PlanVersionID: versionID,
		Price: PriceSnapshot{Amount: decimal.Zero, Interval: "month", IntervalCount: 1}, Actor: Actor{Kind: ActorSystem},
	})
	if err != nil {
		t.Fatalf("迁入: %v", err)
	}
	e.exec(t, ctx, `INSERT INTO subscription_events (subscription_id, event_type, to_status, actor_kind, payload) VALUES (?, 'activated', 'active', 'system', '{"import":"xboard"}')`, imported.ID)
	plain, err := e.svc.Provision(ctx, Provision{
		UserID: newUser(t, e, ctx), PlanID: planID, PlanVersionID: versionID,
		Price: PriceSnapshot{Amount: decimal.Zero, Interval: "month", IntervalCount: 1}, Actor: Actor{Kind: ActorSystem},
	})
	if err != nil {
		t.Fatalf("开通: %v", err)
	}

	got, err := e.svc.ImportedPeriodsBySubscriptions(ctx, []uuid.UUID{imported.ID, plain.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !got[imported.ID] || got[plain.ID] {
		t.Fatalf("迁入 %v、普通 %v，期望 true / false", got[imported.ID], got[plain.ID])
	}

	lapse(t, e, ctx, imported.ID, 3)
	if _, err := e.svc.Extend(ctx, Extension{
		SubscriptionID: imported.ID, UserID: &user, Days: 7,
		Actor: Actor{Kind: ActorUser, ID: &user}, Source: ExtendSourceGiftCard,
	}); err != nil {
		t.Fatal(err)
	}
	got, err = e.svc.ImportedPeriodsBySubscriptions(ctx, []uuid.UUID{imported.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got[imported.ID] {
		t.Fatal("过期后被救回、周期重起，不该再算迁入周期")
	}
}
