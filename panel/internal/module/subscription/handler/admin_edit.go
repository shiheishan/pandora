package handler

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
)

type periodEndRequest struct {
	PeriodEnd string `json:"period_end"`
	Reason    string `json:"reason"`
}

type periodEndResponse struct {
	SubscriptionID string    `json:"subscription_id"`
	UserID         string    `json:"user_id"`
	PreviousEnd    time.Time `json:"previous_end"`
	PeriodEnd      time.Time `json:"period_end"`
}

type quotaLimitRequest struct {
	Metric     string `json:"metric"`
	Period     string `json:"period"`
	LimitBytes *int64 `json:"limit_bytes"`
	Reason     string `json:"reason"`
}

// quotaLimitResponse 是改订阅配额上限的响应。
type quotaLimitResponse struct {
	OK bool `json:"ok"`
}

type changePlanRequest struct {
	PlanID string `json:"plan_id"`
}

// changePlanResponse 是后台换套餐的响应；price_id 为 null 表示目标套餐没有同周期的价格档，device_limit 为 null 表示跟随套餐。
type changePlanResponse struct {
	SubscriptionID string  `json:"subscription_id"`
	UserID         string  `json:"user_id"`
	FromPlanID     string  `json:"from_plan_id"`
	PlanID         string  `json:"plan_id"`
	PlanVersionID  string  `json:"plan_version_id"`
	PriceID        *string `json:"price_id"`
	DeviceLimit    *int    `json:"device_limit"`
}

// adminChangePlan 把一份订阅直接换到另一个套餐，其余不变。
func (h *Handler) adminChangePlan(c *gin.Context) {
	id, ok := subID(c)
	if !ok {
		return
	}
	var req changePlanRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	planID, err := uuid.Parse(req.PlanID)
	if err != nil {
		httpx.Fail(c, errs.Invalid(map[string]string{"plan_id": "请选择套餐"}))
		return
	}
	res, err := h.svc.AdminChangePlan(c.Request.Context(), id, planID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var priceID *string
	if res.PriceID != nil {
		s := res.PriceID.String()
		priceID = &s
	}
	httpx.OK(c, changePlanResponse{
		SubscriptionID: res.SubscriptionID.String(),
		UserID:         res.UserID.String(),
		FromPlanID:     res.FromPlanID.String(),
		PlanID:         res.ToPlanID.String(),
		PlanVersionID:  res.ToVersionID.String(),
		PriceID:        priceID,
		DeviceLimit:    res.DeviceLimit,
	})
}

// adminSetPeriodEnd 把一份正在生效的订阅的到期时间直接改成指定时刻。
func (h *Handler) adminSetPeriodEnd(c *gin.Context) {
	id, ok := subID(c)
	if !ok {
		return
	}
	var req periodEndRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	end, err := time.Parse(time.RFC3339, req.PeriodEnd)
	if err != nil {
		httpx.Fail(c, errs.Invalid(map[string]string{"period_end": "时间格式不正确"}))
		return
	}
	res, err := h.svc.AdminSetPeriodEnd(c.Request.Context(), id, end, req.Reason)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, periodEndResponse{
		SubscriptionID: res.SubscriptionID.String(),
		UserID:         res.UserID.String(),
		PreviousEnd:    utc(res.PreviousEnd),
		PeriodEnd:      utc(res.PeriodEnd),
	})
}

// adminSetQuotaLimit 改一份订阅某个配额行的上限。
func (h *Handler) adminSetQuotaLimit(c *gin.Context) {
	id, ok := subID(c)
	if !ok {
		return
	}
	var req quotaLimitRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.AdminSetQuotaLimit(c.Request.Context(), id, req.Metric, req.Period, req.LimitBytes, req.Reason); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, quotaLimitResponse{OK: true})
}
