package service

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

func TestResellerSettingsDefaultsAndRoundTrip(t *testing.T) {
	ctx := context.Background()
	st := &kvStore{kv: map[string]json.RawMessage{}}
	al := &auditLog{}
	s := newPurchaseService(st, al)

	v, err := s.ResellerSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v.Enabled || v.DiscountBP != 0 || v.DailyLimit != DefaultResellerDailyLimit {
		t.Fatalf("缺省值: %+v", v)
	}

	if v.Levels == nil || len(v.Levels) != 0 {
		t.Fatalf("缺省等级表应是空数组: %#v", v.Levels)
	}

	want := ResellerSettings{Enabled: true, DiscountBP: 2000, DailyLimit: 150, Levels: []ResellerLevel{{Spend: 500000, DiscountBP: 3800}, {Spend: 1000000, DiscountBP: 4000}}}
	if err := s.SetResellerSettings(ctx, want); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ResellerSettings(ctx); !reflect.DeepEqual(got, want) {
		t.Fatalf("回读 %+v want %+v", got, want)
	}
	if len(al.entries) != 1 || al.entries[0].action != auditResellerChanged {
		t.Fatalf("应写一条审计: %+v", al.entries)
	}
	// 没变不写不审计
	if err := s.SetResellerSettings(ctx, want); err != nil {
		t.Fatal(err)
	}
	if len(al.entries) != 1 {
		t.Fatalf("没变不该再审计: %d", len(al.entries))
	}
	// 清空等级表：只改 levels 这一键，回读是空数组
	want.Levels = []ResellerLevel{}
	if err := s.SetResellerSettings(ctx, want); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ResellerSettings(ctx); got.Levels == nil || len(got.Levels) != 0 || len(al.entries) != 2 {
		t.Fatalf("清空后 %#v，审计 %d 条", got.Levels, len(al.entries))
	}
	// nil 是不改：先写回一档，再带 nil 改别的项，等级表保留
	want.Levels = []ResellerLevel{{Spend: 500000, DiscountBP: 3800}}
	if err := s.SetResellerSettings(ctx, want); err != nil {
		t.Fatal(err)
	}
	if err := s.SetResellerSettings(ctx, ResellerSettings{Enabled: true, DiscountBP: 2500, DailyLimit: 150}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ResellerSettings(ctx); got.DiscountBP != 2500 || len(got.Levels) != 1 || got.Levels[0].DiscountBP != 3800 {
		t.Fatalf("nil 等级表应保留库里的: %+v", got)
	}
}

func TestResellerLevelsValidation(t *testing.T) {
	ctx := context.Background()
	s := newPurchaseService(&kvStore{kv: map[string]json.RawMessage{}}, &auditLog{})
	set := func(levels ...ResellerLevel) error {
		return s.SetResellerSettings(ctx, ResellerSettings{DailyLimit: 10, Levels: levels})
	}
	six := make([]ResellerLevel, ResellerLevelsMax+1)
	for i := range six {
		six[i] = ResellerLevel{Spend: int64(i+1) * 100, DiscountBP: 1000 + i*100}
	}
	cases := []struct {
		name   string
		levels []ResellerLevel
		key    string
		msg    string
	}{
		{"超过 5 档", six, "levels", "最多 5 档"},
		{"门槛 0", []ResellerLevel{{Spend: 0, DiscountBP: 3000}}, "levels.0.spend", "门槛要在 0.01 到 1000000 元之间"},
		{"门槛超 100 万", []ResellerLevel{{Spend: ResellerLevelSpendMax + 1, DiscountBP: 3000}}, "levels.0.spend", "门槛要在 0.01 到 1000000 元之间"},
		{"门槛不升", []ResellerLevel{{Spend: 500000, DiscountBP: 3000}, {Spend: 500000, DiscountBP: 3500}}, "levels.1.spend", "门槛要比上一档高"},
		{"折扣 0", []ResellerLevel{{Spend: 100, DiscountBP: 0}}, "levels.0.discount_bp", "折扣要在 0.01% 到 90% 之间"},
		{"折扣超一折", []ResellerLevel{{Spend: 100, DiscountBP: ResellerDiscountBPMax + 1}}, "levels.0.discount_bp", "折扣要在 0.01% 到 90% 之间"},
		{"折扣不更优惠", []ResellerLevel{{Spend: 100, DiscountBP: 3800}, {Spend: 200, DiscountBP: 3800}}, "levels.1.discount_bp", "折扣要比上一档更优惠"},
	}
	for _, c := range cases {
		var e *errs.Error
		if err := set(c.levels...); !errors.As(err, &e) || e.Fields[c.key] != c.msg {
			t.Errorf("%s: 要 fields[%s]=%q，得到 %v", c.name, c.key, c.msg, err)
		}
	}
	// 上下限本身合规
	if err := set(ResellerLevel{Spend: 1, DiscountBP: 1}, ResellerLevel{Spend: ResellerLevelSpendMax, DiscountBP: ResellerDiscountBPMax}); err != nil {
		t.Fatalf("边界值应通过: %v", err)
	}
}

func TestResellerSettingsValidation(t *testing.T) {
	ctx := context.Background()
	s := newPurchaseService(&kvStore{kv: map[string]json.RawMessage{}}, &auditLog{})
	assertFieldValidation(t, s.SetResellerSettings(ctx, ResellerSettings{DiscountBP: -1, DailyLimit: 10}), "discount_bp")
	assertFieldValidation(t, s.SetResellerSettings(ctx, ResellerSettings{DiscountBP: ResellerDiscountBPMax + 1, DailyLimit: 10}), "discount_bp")
	assertFieldValidation(t, s.SetResellerSettings(ctx, ResellerSettings{DailyLimit: 0}), "daily_limit")
	assertFieldValidation(t, s.SetResellerSettings(ctx, ResellerSettings{DailyLimit: ResellerDailyLimitMax + 1}), "daily_limit")
}

// 库里存了越界的值：按缺省值，不让开通失败。
func TestResellerSettingsInvalidStoredFallsBack(t *testing.T) {
	st := &kvStore{kv: map[string]json.RawMessage{
		keyResellerDiscountBP: json.RawMessage(`10000`),
		keyResellerDailyLimit: json.RawMessage(`"x"`),
		keyResellerLevels:     json.RawMessage(`[{"spend":500000,"discount_bp":4000},{"spend":400000,"discount_bp":4500}]`),
	}}
	v, err := newPurchaseService(st, &auditLog{}).ResellerSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v.DiscountBP != 0 || v.DailyLimit != DefaultResellerDailyLimit || v.Levels == nil || len(v.Levels) != 0 {
		t.Fatalf("越界值应按缺省: %+v", v)
	}
}
