package service

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// 月价：按月计费的在售价，N 个月一档的按 N 平分向下取到分；只有年价的套餐不在结果里。
func TestMonthlyPricesPG(t *testing.T) {
	e, ctx := newEnv(t)
	d := decimal.RequireFromString
	monthly := publishedPlan(t, ctx, e, publishedPlanOpts{Tiers: []TierInput{
		{BillingInterval: "month", IntervalCount: 1, UnitAmount: d("10")},
		{BillingInterval: "year", IntervalCount: 1, UnitAmount: d("96")},
	}})
	quarterOnly := publishedPlan(t, ctx, e, publishedPlanOpts{Tiers: []TierInput{
		{BillingInterval: "month", IntervalCount: 3, UnitAmount: d("28")},
	}})
	yearOnly := publishedPlan(t, ctx, e, publishedPlanOpts{Tiers: []TierInput{
		{BillingInterval: "year", IntervalCount: 1, UnitAmount: d("96")},
	}})

	got, err := e.svc.MonthlyPrices(ctx, []uuid.UUID{monthly.ID, quarterOnly.ID, yearOnly.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !got[monthly.ID].Equal(d("10")) {
		t.Errorf("月付套餐月价 %s，期望 10", got[monthly.ID])
	}
	if !got[quarterOnly.ID].Equal(d("9.33")) {
		t.Errorf("季付套餐月价 %s，期望 9.33（28 / 3 向下取到分）", got[quarterOnly.ID])
	}
	if _, ok := got[yearOnly.ID]; ok {
		t.Errorf("只有年价的套餐不该有月价：%v", got[yearOnly.ID])
	}
}
