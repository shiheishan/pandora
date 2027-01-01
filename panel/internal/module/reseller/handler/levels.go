package handler

// 分销等级（service/levels.go）：分销中心总览里的等级，金额一律整数分。

import (
	"time"

	"github.com/aegispanel/aegis/internal/module/reseller/service"
)

// levelDTO 是分销中心总览的等级（GET v1/me/reseller 的 level）：tiers 只有比平时折扣更优惠的档（门槛 spend 是分），
// base_discount_bp 是不看等级的平时折扣，month_spent 是本月到现在的净花费（分，定下个月），resets_at 是下月一号零点。
type levelDTO struct {
	Tiers          []levelTierDTO `json:"tiers"`
	BaseDiscountBP int            `json:"base_discount_bp"`
	MonthSpent     int64          `json:"month_spent"`
	ResetsAt       string         `json:"resets_at"`
}

type levelTierDTO struct {
	Spend      int64 `json:"spend"`
	DiscountBP int   `json:"discount_bp"`
}

func levelDTOOf(cc *cents, v *service.LevelView) *levelDTO {
	if v == nil {
		return nil
	}
	out := &levelDTO{
		Tiers: make([]levelTierDTO, len(v.Tiers)), BaseDiscountBP: v.BaseDiscountBP,
		MonthSpent: cc.of(v.MonthSpent), ResetsAt: v.ResetsAt.UTC().Format(time.RFC3339),
	}
	for i, l := range v.Tiers {
		out.Tiers[i] = levelTierDTO{Spend: l.Spend, DiscountBP: l.DiscountBP}
	}
	return out
}
