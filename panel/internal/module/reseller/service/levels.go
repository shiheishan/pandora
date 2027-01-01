package service

// 分销等级（settings 的 reseller.levels，xiaobai 12-31 定）：全站一张表，「上个月净花满多少元 → 这个月整月几折」。
// 上个月 = 站点时区的自然月（monthBounds），1 号零点换档；净花费 = 分销单实付减去被销毁退回、摊回这些单上的钱
// （order 的 ResellerNetSpend：退款记到被退的单所在的月份，不记在退款那个月）。生效折扣 = 平时折扣（discountOf）
// 与等级折扣里更优惠的那个，开、续、报价、礼品卡开卡与兑换、分站拿货价、总览都经 effectiveDiscount 取同一个值。
// 空表（或没有一档比平时折扣更优惠）时不查库，与上一版逐分一致。

import (
	"context"
	"time"

	"github.com/shopspring/decimal"

	"github.com/aegispanel/aegis/internal/module/reseller/model"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/money"
)

// monthBounds 是站点时区上月一号零点、本月一号零点与下月一号零点；时区无效时按 UTC（同 dayStart）。
func (s *Service) monthBounds(ctx context.Context, now time.Time) (prev, start, next time.Time, err error) {
	loc, err := s.siteLocation(ctx)
	if err != nil {
		return time.Time{}, time.Time{}, time.Time{}, err
	}
	t := now.In(loc)
	cur := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
	return cur.AddDate(0, -1, 0).UTC(), cur.UTC(), cur.AddDate(0, 1, 0).UTC(), nil
}

// effectiveDiscount 是这位分销商这一刻生效的折扣（万分比）：平时折扣与按上月净花费落到的等级折扣取更优惠的那个。
// 读净花费出错返回错误（不当成没有等级：那样会按平时折扣多收钱）。
func (s *Service) effectiveDiscount(ctx context.Context, m model.Reseller, cfg settingssvc.ResellerSettings) (int, error) {
	base := discountOf(m, cfg)
	if !betterLevel(cfg.Levels, base) {
		return base, nil
	}
	prev, start, _, err := s.monthBounds(ctx, s.clock())
	if err != nil {
		return 0, err
	}
	spent, err := s.orders.ResellerNetSpend(ctx, m.UserID, prev, start)
	if err != nil {
		return 0, err
	}
	return max(base, levelDiscount(cfg.Levels, money.MustCents(spent))), nil
}

// betterLevel 是等级表里有没有一档比平时折扣 base 更优惠（表按折扣升序，看最后一档就够）。
func betterLevel(levels []settingssvc.ResellerLevel, base int) bool {
	return len(levels) > 0 && levels[len(levels)-1].DiscountBP > base
}

// levelDiscount 是净花费 spentCents（分）落到的那一档的折扣：门槛不超过它的最高一档；一档都没到为 0。
func levelDiscount(levels []settingssvc.ResellerLevel, spentCents int64) int {
	bp := 0
	for _, l := range levels {
		if spentCents >= l.Spend {
			bp = l.DiscountBP
		}
	}
	return bp
}

// LevelView 是分销中心总览要显示的等级：Tiers 只有比平时折扣 BaseDiscountBP 更优惠的档；MonthSpent 是本月到现在的净花费
// （定下个月的折扣），ResetsAt 是下月一号零点（站点时区）。
type LevelView struct {
	Tiers          []settingssvc.ResellerLevel
	BaseDiscountBP int
	MonthSpent     decimal.Decimal
	ResetsAt       time.Time
}

// myLevel 是总览的等级：没有一档比平时折扣更优惠时为 nil；读出错时也为 nil（只是展示：真正开、续时读错照样报错）。
func (s *Service) myLevel(ctx context.Context, m model.Reseller, cfg settingssvc.ResellerSettings) *LevelView {
	base := discountOf(m, cfg)
	if !betterLevel(cfg.Levels, base) {
		return nil
	}
	_, start, next, err := s.monthBounds(ctx, s.clock())
	if err != nil {
		return nil
	}
	spent, err := s.orders.ResellerNetSpend(ctx, m.UserID, start, next)
	if err != nil {
		return nil
	}
	v := &LevelView{BaseDiscountBP: base, MonthSpent: spent, ResetsAt: next}
	for _, l := range cfg.Levels {
		if l.DiscountBP > base {
			v.Tiers = append(v.Tiers, l)
		}
	}
	return v
}
