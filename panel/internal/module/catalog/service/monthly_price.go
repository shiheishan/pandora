package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/aegispanel/aegis/internal/module/catalog/repo"
)

// MonthlyPrices 是这些套餐在售的月价（元/月）：取按月计费的在售价，N 个月一档的按 N 平分；没有按月价的套餐不在结果里。
// 迁入的订阅没有订单，order 换套餐折算剩余价值时拿它估价；一条 SQL。
func (s *Service) MonthlyPrices(ctx context.Context, planIDs []uuid.UUID) (map[uuid.UUID]decimal.Decimal, error) {
	out := make(map[uuid.UUID]decimal.Decimal, len(planIDs))
	rows, err := s.repo.ActivePrices(ctx, planIDs, repo.NoLock)
	if err != nil {
		return nil, catalogErr(err)
	}
	// ActivePrices 按周期从短到长排，同一套餐取第一条按月价（interval_count 最小的）
	for _, p := range rows {
		if p.BillingInterval != "month" || p.IntervalCount <= 0 {
			continue
		}
		if _, ok := out[p.PlanID]; ok {
			continue
		}
		out[p.PlanID] = p.UnitAmount.Div(decimal.NewFromInt(int64(p.IntervalCount))).RoundDown(2)
	}
	return out, nil
}
