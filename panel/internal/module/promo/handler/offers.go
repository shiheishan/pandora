package handler

import (
	"time"

	"github.com/aegispanel/aegis/internal/module/promo/service"
	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/aegispanel/aegis/internal/pkg/money"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// setDisplayRequest 是改一张券展示对象的请求体：audience 必填，空数组为不展示。
type setDisplayRequest struct {
	Audience []string `json:"audience" binding:"required,max=4,dive,max=16"`
}

// setCouponDisplay 改一张券在用户端展示给哪几类人。
func (h *Handler) setCouponDisplay(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, errs.New(errs.NotFound))
		return
	}
	var req setDisplayRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.SetDisplay(c.Request.Context(), id, req.Audience); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, okResponse{OK: true})
}

// couponOfferResponse 是用户端的一张展示券：金额是整数分，百分比券的 discount_value 是万分比。
type couponOfferResponse struct {
	Code              string     `json:"code"`
	Name              string     `json:"name"`
	DiscountType      string     `json:"discount_type"`
	DiscountValue     int64      `json:"discount_value"`
	MaxDiscount       *int64     `json:"max_discount"`
	MinOrderAmount    int64      `json:"min_order_amount"`
	ApplicablePlanIDs []string   `json:"applicable_plan_ids"`
	ValidUntil        *time.Time `json:"valid_until"`
}

// couponOffersResponse 是 GET v1/me/coupon-offers 的响应；没有可展示的券时 offers 是空数组。
type couponOffersResponse struct {
	Offers []couponOfferResponse `json:"offers"`
}

// couponOffers 返回现在该给当前登录用户看的展示券。
func (h *Handler) couponOffers(c *gin.Context) {
	ctx := c.Request.Context()
	p, ok := authn.From(ctx)
	if !ok {
		httpx.Fail(c, errs.New(errs.Unauthorized))
		return
	}
	offers, err := h.svc.Offers(ctx, p.UserID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := couponOffersResponse{Offers: make([]couponOfferResponse, 0, len(offers))}
	for _, o := range offers {
		item := couponOfferResponse{
			Code:              o.Code,
			Name:              o.Name,
			DiscountType:      o.Face.Kind,
			MinOrderAmount:    money.MustCents(o.MinOrder),
			ApplicablePlanIDs: make([]string, len(o.PlanIDs)),
			ValidUntil:        o.ValidUntil,
		}
		if o.Face.Kind == service.KindPercent {
			item.DiscountValue = o.Face.PercentBP
		} else {
			item.DiscountValue = money.MustCents(o.Face.AmountOff)
		}
		if o.MaxDiscount != nil {
			n := money.MustCents(*o.MaxDiscount)
			item.MaxDiscount = &n
		}
		for i, id := range o.PlanIDs {
			item.ApplicablePlanIDs[i] = id.String()
		}
		out.Offers = append(out.Offers, item)
	}
	httpx.OK(c, out)
}
