package handler

// 分销中心的批量续费与提交前的报价。

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	idemsvc "github.com/aegispanel/aegis/internal/module/idempotency/service"
	"github.com/aegispanel/aegis/internal/module/reseller/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
)

// renewQuotePerMinute 是每个账号每分钟最多报几次续费价（一次最多逐份算 200 份）。
const renewQuotePerMinute = 60

type renewRequest struct {
	SubscriptionIDs []uuid.UUID `json:"subscription_ids"`
	Links           []string    `json:"links"`
	PriceID         *uuid.UUID  `json:"price_id"`
}

type renewedResponse struct {
	Count int   `json:"count"`
	Total int64 `json:"total"`
}

func renewedFrom(r service.Renewed) (renewedResponse, error) {
	var cc cents
	out := renewedResponse{Count: r.Count, Total: cc.of(r.Total)}
	return out, cc.err
}

func renewedReply(r service.Renewed) (idemsvc.Response, error) {
	out, err := renewedFrom(r)
	if err != nil {
		return idemsvc.Response{}, err
	}
	return idemsvc.JSON(http.StatusOK, out)
}

func (h *Handler) renew(c *gin.Context) {
	var req renewRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	got, err := h.svc.Renew(c.Request.Context(), service.RenewInput{SubscriptionIDs: req.SubscriptionIDs, Links: req.Links, PriceID: req.PriceID}, renewedReply)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out, err := renewedFrom(got)
	if err != nil {
		httpx.Fail(c, errs.Wrap(errs.Internal, err))
		return
	}
	httpx.OK(c, out)
}

// renewQuoteResponse 是续费报价；两个日期在全是没用过的订阅时为 null。
type renewQuoteResponse struct {
	Count       int     `json:"count"`
	Total       int64   `json:"total"`
	Balance     int64   `json:"balance"`
	Pending     int     `json:"pending"`
	EarliestEnd *string `json:"earliest_end"`
	LatestEnd   *string `json:"latest_end"`
}

func (h *Handler) quoteRenew(c *gin.Context) {
	var req renewRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	q, err := h.svc.QuoteRenew(c.Request.Context(), service.RenewInput{SubscriptionIDs: req.SubscriptionIDs, Links: req.Links, PriceID: req.PriceID})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var cc cents
	out := renewQuoteResponse{
		Count: q.Count, Total: cc.of(q.Total), Balance: cc.of(q.Balance), Pending: q.Pending,
		EarliestEnd: optTime(q.EarliestEnd), LatestEnd: optTime(q.LatestEnd),
	}
	if cc.err != nil {
		httpx.Fail(c, errs.Wrap(errs.Internal, cc.err))
		return
	}
	httpx.OK(c, out)
}
