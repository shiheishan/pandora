package handler

// 折扣额度（service/discount_quota.go）：分销中心总览带生效中的额度，后台分销商详情能发、能停、看用量。金额一律整数分。

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	idemsvc "github.com/aegispanel/aegis/internal/module/idempotency/service"
	"github.com/aegispanel/aegis/internal/module/reseller/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/aegispanel/aegis/internal/pkg/money"
)

// quotaDTO 是一笔额度：amount、used、remaining 是原价（分），orders 是用到它的单数。
type quotaDTO struct {
	ID         string  `json:"id"`
	DiscountBP int     `json:"discount_bp"`
	Amount     int64   `json:"amount"`
	Used       int64   `json:"used"`
	Remaining  int64   `json:"remaining"`
	Orders     int     `json:"orders"`
	ExpiresAt  string  `json:"expires_at"`
	State      string  `json:"state"`
	Note       string  `json:"note"`
	CreatedAt  string  `json:"created_at"`
	RevokedAt  *string `json:"revoked_at"`
}

func quotaDTOs(cc *cents, vs []service.QuotaView) []quotaDTO {
	out := make([]quotaDTO, len(vs))
	for i, v := range vs {
		out[i] = quotaDTO{
			ID: v.ID.String(), DiscountBP: v.DiscountBP, Amount: cc.of(v.Amount), Used: cc.of(v.Used), Remaining: cc.of(v.Remaining),
			Orders: v.Orders, ExpiresAt: v.ExpiresAt.UTC().Format(time.RFC3339), State: v.State, Note: v.Note,
			CreatedAt: v.CreatedAt.UTC().Format(time.RFC3339), RevokedAt: optTime(v.RevokedAt),
		}
	}
	return out
}

// myQuotaDTO 是分销中心看到的一笔额度：只有几折、多少、剩多少（原价，分）和到期，不带后台备注与用量明细。
type myQuotaDTO struct {
	ID         string `json:"id"`
	DiscountBP int    `json:"discount_bp"`
	Amount     int64  `json:"amount"`
	Remaining  int64  `json:"remaining"`
	ExpiresAt  string `json:"expires_at"`
}

func myQuotaDTOs(cc *cents, vs []service.QuotaView) []myQuotaDTO {
	out := make([]myQuotaDTO, len(vs))
	for i, v := range vs {
		out[i] = myQuotaDTO{ID: v.ID.String(), DiscountBP: v.DiscountBP, Amount: cc.of(v.Amount), Remaining: cc.of(v.Remaining), ExpiresAt: v.ExpiresAt.UTC().Format(time.RFC3339)}
	}
	return out
}

// tierDTO 是每月阶梯与本月进度：threshold、month_amount、remaining 是原价（分），resets_at 是下个月一号零点（站点时区，RFC 3339 UTC）。
type tierDTO struct {
	Threshold   int64  `json:"threshold"`
	DiscountBP  int    `json:"discount_bp"`
	MonthAmount int64  `json:"month_amount"`
	Remaining   int64  `json:"remaining"`
	ResetsAt    string `json:"resets_at"`
}

func tierDTOOf(cc *cents, v *service.TierView) *tierDTO {
	if v == nil {
		return nil
	}
	return &tierDTO{
		Threshold: cc.of(v.Threshold), DiscountBP: v.DiscountBP, MonthAmount: cc.of(v.MonthAmount), Remaining: cc.of(v.Remaining),
		ResetsAt: v.ResetsAt.UTC().Format(time.RFC3339),
	}
}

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

func (h *Handler) adminDiscountQuotas(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	got, err := h.svc.AdminDiscountQuotas(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var cc cents
	out := struct {
		Released    bool       `json:"released"`
		Items       []quotaDTO `json:"items"`
		MonthlyTier *tierDTO   `json:"monthly_tier"`
	}{got.Released, quotaDTOs(&cc, got.Items), tierDTOOf(&cc, got.Tier)}
	if cc.err != nil {
		httpx.Fail(c, errs.Wrap(errs.Internal, cc.err))
		return
	}
	httpx.OK(c, out)
}

// grantQuotaRequest 是后台发一笔额度：discount_bp 万分比，amount 原价合计（分），expires_at 到期时刻（RFC 3339）。
type grantQuotaRequest struct {
	DiscountBP int    `json:"discount_bp"`
	Amount     int64  `json:"amount"`
	ExpiresAt  string `json:"expires_at"`
	Note       string `json:"note"`
}

func (h *Handler) grantDiscountQuota(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req grantQuotaRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	at, err := time.Parse(time.RFC3339, req.ExpiresAt)
	if err != nil {
		httpx.Fail(c, errs.Invalid(map[string]string{"expires_at": "到期时间格式不对"}))
		return
	}
	qid, err := h.svc.GrantDiscountQuota(c.Request.Context(), id, service.QuotaGrant{
		DiscountBP: req.DiscountBP, Amount: money.FromCents(req.Amount), ExpiresAt: at, Note: req.Note,
	}, grantedReply)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.Created(c, grantedResponse{qid.String()})
}

type grantedResponse struct {
	ID string `json:"id"`
}

// grantedReply 是发额度的幂等重放响应，与首发同形。
func grantedReply(id uuid.UUID) (idemsvc.Response, error) {
	return idemsvc.JSON(http.StatusCreated, grantedResponse{id.String()})
}

// monthlyTierRequest 是后台配每月阶梯：threshold 是门槛（原价，分），null 是清掉；discount_bp 是过了门槛之后的折扣（万分比）。
type monthlyTierRequest struct {
	Threshold  *int64 `json:"threshold"`
	DiscountBP int    `json:"discount_bp"`
}

func (h *Handler) setMonthlyTier(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req monthlyTierRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	var in *service.TierSetting
	if req.Threshold != nil {
		in = &service.TierSetting{Threshold: money.FromCents(*req.Threshold), DiscountBP: req.DiscountBP}
	}
	if err := h.svc.SetMonthlyTier(c.Request.Context(), id, in); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.NoContent(c)
}

func (h *Handler) revokeDiscountQuota(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	qid, err := uuid.Parse(c.Param("qid"))
	if err != nil {
		httpx.Fail(c, errs.New(errs.NotFound))
		return
	}
	if err := h.svc.RevokeDiscountQuota(c.Request.Context(), id, qid); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.NoContent(c)
}
