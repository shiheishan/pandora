package handler

import (
	"github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/gin-gonic/gin"
)

// 分销设置（GET/POST v1/settings/reseller），整份写。
type resellerSettingsResponse struct {
	Enabled    bool `json:"enabled"`
	DiscountBP int  `json:"discount_bp"`
	DailyLimit int  `json:"daily_limit"`
	// GiftCardPrefix 是分销礼品卡卡密的前缀（空 = 没有前缀）
	GiftCardPrefix string `json:"gift_card_prefix"`
	// Levels 是分销等级表，按门槛升序，永远是数组（空 = 没有等级）
	Levels []resellerLevelDTO `json:"levels"`
}

// resellerLevelDTO 是等级表的一档：上个月净花满 spend（分），这个月按 discount_bp（万分比，3800 = 6.2 折）。
type resellerLevelDTO struct {
	Spend      int64 `json:"spend"`
	DiscountBP int   `json:"discount_bp"`
}

type setResellerSettingsRequest struct {
	Enabled    *bool `json:"enabled"`
	DiscountBP *int  `json:"discount_bp"`
	DailyLimit *int  `json:"daily_limit"`
	// GiftCardPrefix 不传 = 不改（整份写里唯一可省的一项，旧版后台页面不带它）
	GiftCardPrefix *string `json:"gift_card_prefix"`
	// Levels 不传（或 null）= 不改（现有后台页面与 prod-admin 的配方不带它），[] = 清空
	Levels *[]resellerLevelDTO `json:"levels"`
}

func toResellerSettingsResponse(v service.ResellerSettings) resellerSettingsResponse {
	levels := make([]resellerLevelDTO, len(v.Levels))
	for i, l := range v.Levels {
		levels[i] = resellerLevelDTO{Spend: l.Spend, DiscountBP: l.DiscountBP}
	}
	return resellerSettingsResponse{Enabled: v.Enabled, DiscountBP: v.DiscountBP, DailyLimit: v.DailyLimit, GiftCardPrefix: v.GiftCardPrefix, Levels: levels}
}

func (h *Handler) getResellerSettings(c *gin.Context) {
	v, err := h.svc.ResellerSettings(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, toResellerSettingsResponse(v))
}

func (h *Handler) setResellerSettings(c *gin.Context) {
	ctx := c.Request.Context()
	var req setResellerSettingsRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	fields := map[string]string{}
	if req.Enabled == nil {
		fields["enabled"] = "必填"
	}
	if req.DiscountBP == nil {
		fields["discount_bp"] = "必填"
	}
	if req.DailyLimit == nil {
		fields["daily_limit"] = "必填"
	}
	if len(fields) > 0 {
		httpx.Fail(c, errs.Invalid(fields))
		return
	}
	next := service.ResellerSettings{Enabled: *req.Enabled, DiscountBP: *req.DiscountBP, DailyLimit: *req.DailyLimit}
	if req.GiftCardPrefix != nil {
		next.GiftCardPrefix = *req.GiftCardPrefix
	} else {
		cur, err := h.svc.ResellerSettings(ctx)
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		next.GiftCardPrefix = cur.GiftCardPrefix
	}
	// 不带 levels 时 next.Levels 留 nil，由 service 在锁里保留库里的表
	if req.Levels != nil {
		next.Levels = make([]service.ResellerLevel, len(*req.Levels))
		for i, l := range *req.Levels {
			next.Levels[i] = service.ResellerLevel{Spend: l.Spend, DiscountBP: l.DiscountBP}
		}
	}
	if err := h.svc.SetResellerSettings(ctx, next); err != nil {
		httpx.Fail(c, err)
		return
	}
	v, err := h.svc.ResellerSettings(ctx)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, toResellerSettingsResponse(v))
}
