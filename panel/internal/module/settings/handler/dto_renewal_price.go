package handler

import (
	"github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/gin-gonic/gin"
)

type renewalPriceResponse struct {
	KeepPrice bool `json:"keep_price"`
	KeepDays  int  `json:"keep_days"`
}

type setRenewalPriceRequest struct {
	KeepPrice *bool `json:"keep_price"`
	KeepDays  *int  `json:"keep_days"`
}

func renewalPriceOut(v service.RenewalPrice) renewalPriceResponse {
	return renewalPriceResponse{KeepPrice: v.KeepPrice, KeepDays: v.KeepDays}
}

func (h *Handler) getRenewalPrice(c *gin.Context) {
	v, err := h.svc.RenewalPrice(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, renewalPriceOut(v))
}

// setRenewalPrice 整份写：两项都必填。
func (h *Handler) setRenewalPrice(c *gin.Context) {
	ctx := c.Request.Context()
	var req setRenewalPriceRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	fields := map[string]string{}
	if req.KeepPrice == nil {
		fields["keep_price"] = "必填"
	}
	if req.KeepDays == nil {
		fields["keep_days"] = "必填"
	}
	if len(fields) > 0 {
		httpx.Fail(c, errs.Invalid(fields))
		return
	}
	if err := h.svc.SetRenewalPrice(ctx, service.RenewalPrice{KeepPrice: *req.KeepPrice, KeepDays: *req.KeepDays}); err != nil {
		httpx.Fail(c, err)
		return
	}
	v, err := h.svc.RenewalPrice(ctx)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, renewalPriceOut(v))
}
