// Package handler 是 promo 模块的 HTTP 层：后台优惠券管理，和用户端的展示券。
package handler

import (
	"context"

	"github.com/aegispanel/aegis/internal/module/promo/service"
	"github.com/aegispanel/aegis/internal/pkg/route"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Service 是 handler 用到的 promo service 方法；*service.Service 实现它。
type Service interface {
	CreateCoupon(ctx context.Context, code string, spec service.Spec) (uuid.UUID, string, error)
	GenerateCoupons(ctx context.Context, prefix string, count int, spec service.Spec) ([]string, error)
	SetStatus(ctx context.Context, id uuid.UUID, status string) error
	ListCoupons(ctx context.Context, f service.ListFilter, limit, offset int) ([]service.Coupon, int64, error)
	Redemptions(ctx context.Context, id uuid.UUID) ([]service.Redemption, error)
	DeleteCoupon(ctx context.Context, id uuid.UUID) (string, error)
	PreviewDelete(ctx context.Context, id uuid.UUID) (service.DeletePreview, error)
	SetDisplay(ctx context.Context, id uuid.UUID, audience []string) error
	Offers(ctx context.Context, userID uuid.UUID) ([]service.Offer, error)
}

var _ Service = (*service.Service)(nil)
var _ route.Module = (*Handler)(nil)

// Handler 是 promo 模块的 HTTP 入口。
type Handler struct{ svc Service }

// New 构造 Handler。
func New(svc Service) *Handler { return &Handler{svc: svc} }

// RegisterAdmin 注册后台优惠券路由。
func (h *Handler) RegisterAdmin(v1 *gin.RouterGroup, k route.Kit) {
	v1.GET("/coupons", k.RequireAuth, h.listCoupons)
	v1.GET("/coupons/:id/redemptions", k.RequireAuth, h.couponRedemptions)
	v1.POST("/coupons", k.RequireAuth, h.createCoupon)
	v1.POST("/coupons/batch", k.RequireAuth, k.Idempotency("coupon_batch_generate"), h.generateCoupons)
	v1.POST("/coupons/:id/status", k.RequireAuth, h.setCouponStatus)
	v1.POST("/coupons/:id/display", k.RequireAuth, h.setCouponDisplay)
	v1.DELETE("/coupons/:id", k.RequireAuth, k.Idempotency("coupon_delete"), h.deleteCoupon)
	v1.GET("/coupons/:id/delete-preview", k.RequireAuth, h.couponDeletePreview)
}

// RegisterPublic 注册用户端路由：只有展示券这一个读口。券的金额照旧只走 order 的 v1/me/checkout/quote。
func (h *Handler) RegisterPublic(v1 *gin.RouterGroup, k route.Kit) {
	// 展示券对这个账号关着（发布开关 release.marketing.coupon_offers，service 里按账号判）时回空列表
	v1.GET("/me/coupon-offers", k.RequireAuth, h.couponOffers)
}
