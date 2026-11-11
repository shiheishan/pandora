package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/aegispanel/aegis/internal/pkg/httpx"
)

// trafficOverrideRequest 是 POST /subscriptions/:id/traffic-override：mode 为 plan（跟随套餐，即清除）/ limit / unlimited，
// limit_bytes 只在 limit 时给（0–10 TiB）。
type trafficOverrideRequest struct {
	Mode       string `json:"mode"`
	LimitBytes *int64 `json:"limit_bytes"`
}

// speedOverrideRequest 是 POST /subscriptions/:id/speed-override：throttle_kbps 为 null 跟随套餐（即清除），0 不限速。
type speedOverrideRequest struct {
	ThrottleKbps *int `json:"throttle_kbps"`
}

// adminSetTrafficOverride 设或清一份订阅的每期流量覆盖（校验在 service）。
func (h *Handler) adminSetTrafficOverride(c *gin.Context) {
	id, ok := subID(c)
	if !ok {
		return
	}
	var req trafficOverrideRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.AdminSetTrafficOverride(c.Request.Context(), id, req.Mode, req.LimitBytes); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, okResponse{OK: true})
}

// adminSetSpeedOverride 设或清一份订阅的限速覆盖（校验在 service）。
func (h *Handler) adminSetSpeedOverride(c *gin.Context) {
	id, ok := subID(c)
	if !ok {
		return
	}
	var req speedOverrideRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.AdminSetSpeedOverride(c.Request.Context(), id, req.ThrottleKbps); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, okResponse{OK: true})
}
