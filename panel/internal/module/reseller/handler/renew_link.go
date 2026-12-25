package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/aegispanel/aegis/internal/pkg/httpx"
)

type renewURLRequest struct {
	RenewURL string `json:"renew_url"`
}

func (h *Handler) setRenewURL(c *gin.Context) {
	var req renewURLRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.SetRenewURL(c.Request.Context(), req.RenewURL); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.NoContent(c)
}
