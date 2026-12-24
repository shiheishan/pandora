package handler

import (
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/gin-gonic/gin"
)

// 过期召回邮件里的「没续原因」：用户端不登录、凭链接里的签名令牌记一次；后台看各原因的次数。

type churnReasonRequest struct {
	Token  string `json:"token" binding:"required,max=200"`
	Reason string `json:"reason" binding:"required,max=32"`
}

type churnReasonResponse struct {
	SubscriptionID string `json:"subscription_id"`
	Reason         string `json:"reason"`   // 这一期记下的原因（先点的为准）
	Recorded       bool   `json:"recorded"` // 这次新记的；false = 之前已经记过
}

type churnReasonStatDTO struct {
	Reason  string `json:"reason"`
	Total   int64  `json:"total"`
	Last30d int64  `json:"last_30d"`
}

type churnReasonStatsResponse struct {
	Reasons []churnReasonStatDTO `json:"reasons"`
}

func (h *Handler) recordChurnReason(c *gin.Context) {
	var req churnReasonRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	a, err := h.svc.RecordChurnReason(c.Request.Context(), req.Token, req.Reason)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, churnReasonResponse{SubscriptionID: a.SubscriptionID.String(), Reason: a.Reason, Recorded: a.Recorded})
}

func (h *Handler) churnReasonStats(c *gin.Context) {
	rows, err := h.svc.ChurnReasonStats(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := churnReasonStatsResponse{Reasons: make([]churnReasonStatDTO, len(rows))}
	for i, r := range rows {
		out.Reasons[i] = churnReasonStatDTO{Reason: r.Reason, Total: r.Total, Last30d: r.Last30d}
	}
	httpx.OK(c, out)
}
