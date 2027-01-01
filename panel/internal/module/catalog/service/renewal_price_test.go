package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// 续费保持原价的取价规则（开发说明第 5.1 节，验收第 7 节）：原价 20、现价 25、保留 3 天。
func TestPickRenewalPrice(t *testing.T) {
	plan, otherPlan := uuid.New(), uuid.New()
	price := func(planID uuid.UUID, amount, interval string, status string) Price {
		return Price{ID: uuid.New(), PlanID: planID, UnitAmount: decimal.RequireFromString(amount), BillingInterval: interval, IntervalCount: 1, Status: status}
	}
	kept := price(plan, "20", "month", PriceArchived)
	cur := price(plan, "25", "month", PriceActive)
	year := price(plan, "200", "year", PriceActive)
	end := time.Date(2027, 1, 10, 8, 0, 0, 0, time.UTC)
	keep := KeepFor(3, &kept.ID, end)
	active := []Price{year, cur}
	p := func(v Price) *Price { return &v }
	stranger := uuid.New()

	cases := []struct {
		name   string
		in     RenewalPriceInput
		want   *Price // nil = 没有能用的价
		kept   bool
		lapsed bool
	}{
		{name: "未到期续原价", in: RenewalPriceInput{Kept: &kept, Active: active, Keep: keep, Now: end.Add(-time.Hour)}, want: &kept, kept: true},
		{name: "正好 72 小时仍保留", in: RenewalPriceInput{Kept: &kept, Active: active, Keep: keep, Now: end.Add(72 * time.Hour)}, want: &kept, kept: true},
		{name: "72 小时加 1 秒按现价", in: RenewalPriceInput{Kept: &kept, Active: active, Keep: keep, Now: end.Add(72*time.Hour + time.Second)}, want: &cur, lapsed: true},
		{name: "点名原价 id 与不点名一样", in: RenewalPriceInput{Kept: &kept, Active: active, Want: &kept, Keep: keep, Now: end}, want: &kept, kept: true},
		{name: "点名同时长的现价也按原价", in: RenewalPriceInput{Kept: &kept, Active: active, Want: &cur, Keep: keep, Now: end}, want: &kept, kept: true},
		{name: "月付改年付按年付现价", in: RenewalPriceInput{Kept: &kept, Active: active, Want: &year, Keep: keep, Now: end}, want: &year},
		{name: "降价后取低（现价）", in: RenewalPriceInput{Kept: &kept, Active: []Price{price(plan, "15", "month", PriceActive)}, Keep: keep, Now: end}, want: p(price(plan, "15", "month", PriceActive))},
		{name: "原价等于现价取现价", in: RenewalPriceInput{Kept: &kept, Active: []Price{price(plan, "20", "month", PriceActive)}, Keep: keep, Now: end}, want: p(price(plan, "20", "month", PriceActive))},
		{name: "该时长停售，保留期内按原价", in: RenewalPriceInput{Kept: &kept, Active: []Price{year}, Keep: keep, Now: end}, want: &kept, kept: true},
		{name: "该时长停售且过了保留期", in: RenewalPriceInput{Kept: &kept, Active: []Price{year}, Keep: keep, Now: end.Add(73 * time.Hour)}},
		{name: "别的归档价 id 不收", in: RenewalPriceInput{Kept: &kept, Active: active, Want: p(price(plan, "1", "month", PriceArchived)), Keep: keep, Now: end}},
		{name: "别的套餐的价不收", in: RenewalPriceInput{Kept: &kept, Active: active, Want: p(price(otherPlan, "1", "month", PriceActive)), Keep: keep, Now: end}},
		{name: "保留价与原价对不上（不是本人这份的）", in: RenewalPriceInput{Kept: &kept, Active: active, Keep: KeepFor(3, &stranger, end), Now: end}, want: &cur},
		{name: "开关关着按现价", in: RenewalPriceInput{Kept: &kept, Active: active, Now: end}, want: &cur},
		{name: "没有价格记录按选的现价", in: RenewalPriceInput{Active: active, Want: &cur, Keep: nil, Now: end}, want: &cur},
		{name: "没有价格记录也没选", in: RenewalPriceInput{Active: active, Now: end}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.in.PlanID = plan
			got, ok := PickRenewalPrice(tc.in)
			if tc.want == nil {
				if ok {
					t.Fatalf("应取不到价，得到 %s", got.Price.UnitAmount)
				}
				return
			}
			if !ok {
				t.Fatal("应取到价")
			}
			if !got.Price.UnitAmount.Equal(tc.want.UnitAmount) || got.Price.BillingInterval != tc.want.BillingInterval {
				t.Fatalf("价：得到 %s %s，期望 %s %s", got.Price.UnitAmount, got.Price.BillingInterval, tc.want.UnitAmount, tc.want.BillingInterval)
			}
			if got.Kept != tc.kept || got.Lapsed != tc.lapsed {
				t.Fatalf("kept=%v lapsed=%v，期望 kept=%v lapsed=%v", got.Kept, got.Lapsed, tc.kept, tc.lapsed)
			}
			if tc.kept && (got.KeepUntil == nil || !got.KeepUntil.Equal(end.Add(72*time.Hour))) {
				t.Fatalf("保留截止：得到 %v", got.KeepUntil)
			}
		})
	}
}

// 截止时间跟着到期时间走，开关关着（0 天）或没有价格记录时没有保留价。
func TestKeepFor(t *testing.T) {
	id := uuid.New()
	end := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	if k := KeepFor(3, &id, end); k == nil || k.PriceID != id || !k.Until.Equal(end.Add(72*time.Hour)) {
		t.Fatalf("3 天：%+v", k)
	}
	if KeepFor(0, &id, end) != nil || KeepFor(3, nil, end) != nil || KeepFor(3, &uuid.Nil, end) != nil {
		t.Fatal("关着或没有价格记录时应为 nil")
	}
}
