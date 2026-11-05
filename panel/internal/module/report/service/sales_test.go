package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	ordersvc "github.com/aegispanel/aegis/internal/module/order/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
)

func TestSalesInsightFoldsPlansAndBucketsExpiry(t *testing.T) {
	e := newTestEnv()
	ctx := context.Background()
	d := func(s string) decimal.Decimal { return decimal.RequireFromString(s) }

	plans := make([]ordersvc.PlanSales, 8)
	for i := range plans {
		plans[i] = ordersvc.PlanSales{PlanID: uuid.New(), Name: "套餐", Amount: d("10"), Orders: 1}
	}
	e.ports.sales = ordersvc.SalesBreakdown{
		Kinds: []ordersvc.KindSales{{Kind: "new", Amount: d("30"), Orders: 3}, {Kind: "renewal", Amount: d("50"), Orders: 5}},
		Plans: plans,
	}

	paid, unpaid, later := uuid.New(), uuid.New(), uuid.New()
	e.ports.expiring = []subsvc.ExpiringSubscription{
		{ID: paid, PeriodEnd: testNow.Add(2 * 24 * time.Hour)},
		{ID: unpaid, PeriodEnd: testNow.Add(5 * 24 * time.Hour)},
		{ID: later, PeriodEnd: testNow.Add(20 * 24 * time.Hour)},
	}
	e.ports.lastPaid = map[uuid.UUID]decimal.Decimal{paid: d("30"), later: d("100")}

	got, err := e.svc.SalesInsight(ctx, 30)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Plans) != salesTopPlans+1 || got.Plans[salesTopPlans].Name != "其它套餐" || !got.Plans[salesTopPlans].Amount.Equal(d("20")) || got.Plans[salesTopPlans].Orders != 2 {
		t.Fatalf("套餐拆分应单列前 %d 个、其余并进「其它套餐」: %+v", salesTopPlans, got.Plans)
	}
	if len(got.Kinds) != 2 || got.Kinds[1].Kind != "renewal" {
		t.Fatalf("kinds: %+v", got.Kinds)
	}
	want := []ExpiringBucket{
		{WithinDays: 3, Count: 1, Estimate: d("30"), NoHistory: 0},
		{WithinDays: 7, Count: 2, Estimate: d("30"), NoHistory: 1},
		{WithinDays: 30, Count: 3, Estimate: d("130"), NoHistory: 1},
	}
	for i, w := range want {
		g := got.Expiring[i]
		if g.WithinDays != w.WithinDays || g.Count != w.Count || !g.Estimate.Equal(w.Estimate) || g.NoHistory != w.NoHistory {
			t.Fatalf("expiring[%d] 要 %+v 得 %+v", i, w, g)
		}
	}
}

func TestSalesInsightEmpty(t *testing.T) {
	e := newTestEnv()
	got, err := e.svc.SalesInsight(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Kinds) != 0 || len(got.Plans) != 0 || len(got.Expiring) != 3 || got.Expiring[2].Count != 0 {
		t.Fatalf("空数据应给空列表与三档 0: %+v", got)
	}
}
