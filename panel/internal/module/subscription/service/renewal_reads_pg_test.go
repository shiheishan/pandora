package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// 续费批次的订阅期：续上的那期取 renewed 事件的 previous_end 与事件时刻；没续的取 current_period_end；
// 后台终止的（expired 事件带 reason）整份不算，自然到期的（expired 事件不带 reason）照算；窗口外的不算。
func TestRenewalPeriodsPG(t *testing.T) {
	e := newEnv(t)
	ctx := e.txCtx()
	planID, verID := newPlan(t, e, ctx, quotaSpec{MetricTraffic, PeriodCycle, i64(gib)})
	at := func(m time.Month, d int) time.Time { return time.Date(2001, m, d, 4, 0, 0, 0, time.UTC) }
	event := func(sub uuid.UUID, typ string, payload string, occurred time.Time) {
		e.exec(t, ctx, `INSERT INTO subscription_events (subscription_id, event_type, to_status, actor_kind, payload, occurred_at)
			VALUES (?, ?, 'active', 'system', ?::jsonb, ?)`, sub, typ, payload, occurred)
	}

	renewed := provision(t, e, ctx, newUser(t, e, ctx), planID, verID, "续上的")
	expireSetPeriod(t, e, ctx, renewed.ID, StatusActive, at(5, 20)) // 这期续到 5-20，窗口外
	event(renewed.ID, EventRenewed, `{"previous_end": "2001-04-20T04:00:00Z"}`, at(4, 18))

	lapsed := provision(t, e, ctx, newUser(t, e, ctx), planID, verID, "没续的")
	expireSetPeriod(t, e, ctx, lapsed.ID, StatusExpired, at(4, 10))
	event(lapsed.ID, EventExpired, `{"period_end": "2001-04-10T04:00:00Z"}`, at(4, 10))

	terminated := provision(t, e, ctx, newUser(t, e, ctx), planID, verID, "后台终止的")
	expireSetPeriod(t, e, ctx, terminated.ID, StatusExpired, at(4, 12))
	event(terminated.ID, EventExpired, `{"reason": "退款", "previous_end": "2001-04-30T04:00:00Z"}`, at(4, 12))

	outside := provision(t, e, ctx, newUser(t, e, ctx), planID, verID, "窗口外")
	expireSetPeriod(t, e, ctx, outside.ID, StatusExpired, at(3, 31))

	got, err := e.svc.RenewalPeriods(ctx, at(4, 1), at(5, 1))
	if err != nil {
		t.Fatal(err)
	}
	mine := map[uuid.UUID][]RenewalPeriod{}
	for _, p := range got {
		switch p.SubscriptionID {
		case renewed.ID, lapsed.ID, terminated.ID, outside.ID:
			mine[p.SubscriptionID] = append(mine[p.SubscriptionID], p)
		}
	}
	if len(mine) != 2 || len(mine[renewed.ID]) != 1 || len(mine[lapsed.ID]) != 1 {
		t.Fatalf("应只有续上的与没续的各一期: %+v", mine)
	}
	r := mine[renewed.ID][0]
	if !r.PeriodEnd.Equal(at(4, 20)) || r.RenewedAt == nil || !r.RenewedAt.Equal(at(4, 18)) || r.HasOrder || r.UserID != renewed.UserID || !r.CreatedAt.Equal(renewed.CreatedAt) {
		t.Fatalf("续上的那期 = %+v", r)
	}
	l := mine[lapsed.ID][0]
	if !l.PeriodEnd.Equal(at(4, 10)) || l.RenewedAt != nil {
		t.Fatalf("没续的那期 = %+v", l)
	}
}
