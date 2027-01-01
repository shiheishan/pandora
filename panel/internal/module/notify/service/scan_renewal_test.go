package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
)

// 到期提醒里的续费价与续费报价同一个取价（验收 #21）：原价 20（已归档）、现价 25、保留 3 天；关着时与原来一样写现价。
func TestRenewPriceTextKeepPrice(t *testing.T) {
	plan := uuid.New()
	kept := catalogsvc.Price{ID: uuid.New(), PlanID: plan, UnitAmount: decimal.RequireFromString("20"), BillingInterval: "month", IntervalCount: 1, Status: catalogsvc.PriceArchived}
	cur := catalogsvc.Price{ID: uuid.New(), PlanID: plan, UnitAmount: decimal.RequireFromString("25"), BillingInterval: "month", IntervalCount: 1, Status: catalogsvc.PriceActive}
	end := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	c := subsvc.NotifyCandidate{PlanID: plan, PriceID: &kept.ID, PeriodEnd: end}
	prices := map[uuid.UUID]catalogsvc.Price{kept.ID: kept}
	tiers := []catalogsvc.Price{cur}
	loc := time.FixedZone("CST", 8*3600)

	cases := []struct {
		name string
		keep renewalKeep
		want string
	}{
		{"关着按现价", renewalKeep{days: 0, loc: loc, now: end}, "25.00 元（月付）"},
		{"到期前按原价并写截止", renewalKeep{days: 3, loc: loc, now: end.Add(-7 * 24 * time.Hour)}, "20.00 元（月付，老用户价，保留到 2027-01-13 08:00）"},
		{"过了保留期按现价", renewalKeep{days: 3, loc: loc, now: end.Add(72*time.Hour + time.Second)}, "25.00 元（月付）"},
	}
	for _, tc := range cases {
		if got := renewPriceText(c, prices, tiers, tc.keep); got != tc.want {
			t.Errorf("%s：得到 %q，期望 %q", tc.name, got, tc.want)
		}
	}
}
