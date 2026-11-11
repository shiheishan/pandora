package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// ImportedSubscription 是迁入工具给出的一份订阅：用户、套餐版本、沿用的订阅令牌、到期、流量总量与已用。
type ImportedSubscription struct {
	UserID        uuid.UUID
	PlanID        uuid.UUID
	PlanVersionID uuid.UUID
	// Token 是旧系统的订阅令牌，沿用后原订阅链接继续可用
	Token string
	// End 是到期时刻；nil = 永久（只有一次性套餐允许）
	End *time.Time
	// TrafficLimit、TrafficUsed 是流量上限与本期已用，字节
	TrafficLimit int64
	TrafficUsed  int64
	// NextReset 是旧系统下一次流量重置的时刻（每月重置的套餐把本期窗口对齐到它）；nil 或已过去则从现在起算
	NextReset *time.Time
}

// ImportSubscription 开一份迁入的订阅（迁入工具用）：沿用令牌，流量上限与已用按旧系统写入，
// 已到期的当场转 expired（可续费，是否还能续看套餐状态与续费窗口）。价格快照记 0 元，因为迁入没有订单。在 ctx 的事务里执行。
func (s *Service) ImportSubscription(ctx context.Context, in ImportedSubscription) (Subscription, error) {
	if in.UserID == uuid.Nil || in.Token == "" || in.TrafficLimit < 0 || in.TrafficUsed < 0 {
		return Subscription{}, errs.Wrap(errs.Internal, errMissing("ImportedSubscription"))
	}
	plan, err := s.planOf(ctx, in.PlanID)
	if err != nil {
		return Subscription{}, err
	}
	v, err := s.versionFor(ctx, in.PlanID, in.PlanVersionID)
	if err != nil {
		return Subscription{}, err
	}
	v = withPlanTraffic(v, plan)
	now := s.clock()

	price := PriceSnapshot{Amount: decimal.Zero, Interval: "one_time", IntervalCount: 1}
	start := now
	var end time.Time
	permanent := false
	switch {
	case plan.Kind == catalogsvc.KindOneTime:
		if in.End != nil {
			end = in.End.Truncate(time.Microsecond)
		} else {
			end = PeriodEndFor(start, price)
			permanent = true
		}
	case in.End == nil:
		return Subscription{}, ErrNeedExpiry
	default:
		price.Interval = "month"
		end = in.End.Truncate(time.Microsecond)
		if !end.After(now) {
			start = end.AddDate(0, -1, 0)
		}
	}
	pv := Provision{
		UserID: in.UserID, PlanID: in.PlanID, PlanVersionID: in.PlanVersionID,
		Price: price, Actor: Actor{Kind: ActorSystem}, importToken: in.Token,
	}
	var out Subscription
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		m, err := s.provisionAt(ctx, pv, v, "", start, end, permanent, map[string]any{"import": "xboard"})
		if err != nil {
			return err
		}
		qs, err := s.repo.QuotasBySubscriptions(ctx, []uuid.UUID{m.ID}, true)
		if err != nil {
			return subErr(err)
		}
		for _, q := range qs {
			if q.Metric != MetricTraffic {
				continue
			}
			cols := map[string]any{"limit_value": in.TrafficLimit, "consumed": in.TrafficUsed}
			if q.Period == PeriodMonth && in.NextReset != nil && in.NextReset.After(now) {
				cols["period_start"] = in.NextReset.AddDate(0, -1, 0)
				cols["period_end"] = *in.NextReset
			}
			if err := s.repo.UpdateQuota(ctx, q.ID, cols); err != nil {
				return subErr(err)
			}
		}
		if !end.After(now) {
			if _, err := s.repo.TransitionStatus(ctx, []uuid.UUID{m.ID}, StatusActive, StatusExpired, now); err != nil {
				return subErr(err)
			}
			m.Status = StatusExpired
		}
		out = toSubscription(m)
		return nil
	})
	return out, err
}
