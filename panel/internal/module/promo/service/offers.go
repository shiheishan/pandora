package service

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	"github.com/aegispanel/aegis/internal/module/promo/model"
	"github.com/aegispanel/aegis/internal/module/promo/repo"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 本文件是「券在用户端展示」（00264）：管理员给一张券勾展示对象，用户端只拿到当前登录用户用得了的展示券。
// 展示不改券的任何使用规则：用不用得上仍由报价与建单的 apply 判，这里只是提前筛一遍，免得弹一张点进去才被拒的券。

// 展示对象。分法按「这张券能不能让他比现在多付」：
// 已经在按券的门槛付钱的人（长周期、专线）不在 monthly 里，弹给他们只是白让利。
const (
	// AudienceNew 是没付过钱的人。
	AudienceNew = "new"
	// AudienceLapsed 是付过钱、现在没有生效中套餐的人。
	AudienceLapsed = "lapsed"
	// AudienceMonthly 是生效的套餐都是月付、每月付的钱低于这张券门槛的人（券没有门槛时不看金额）。
	AudienceMonthly = "monthly"
	// AudienceOther 是其余有生效套餐的人。
	AudienceOther = "other"
)

// audienceOrder 是展示对象的固定顺序（响应、审计都按它排）。
var audienceOrder = []string{AudienceNew, AudienceLapsed, AudienceMonthly, AudienceOther}

const (
	// OffersMax 是一次发给用户端的展示券上限：弹窗和横条放不下更多。
	OffersMax = 3
	// offerScan 是筛之前从库里取的展示券上限（按对象、用户组、每人次数筛掉的不占 OffersMax）。
	offerScan = 50

	// ActionDisplayChange 是改展示对象的审计动作。
	ActionDisplayChange = "coupon.display_change"
)

// LiveSub 是用户一份生效中的套餐里，判展示对象要用的两样。
type LiveSub struct {
	// Monthly 为真是订阅套餐、按 1 个月一期付的
	Monthly bool
	// Amount 是这一期付的价（元）
	Amount decimal.Decimal
}

// Buyer 是判展示对象要知道的购买情况。
type Buyer struct {
	// Paid 为真是付过钱（口径同 order 的 HasPaidOrder）
	Paid bool
	// Live 是生效中的套餐（不含分销订阅）
	Live []LiveSub
}

// BuyerReader 取用户的购买情况；app 层用 order 与 subscription 适配，启动装配时经 UseBuyers 注入。
type BuyerReader interface {
	Buyer(ctx context.Context, userID uuid.UUID) (Buyer, error)
}

// OfferGate 报告展示券对这个账号开没开（发布开关 release.marketing.coupon_offers，按账号读）；
// app 层用 settings 适配，启动装配时经 UseOfferGate 注入。
type OfferGate interface {
	OffersEnabled(ctx context.Context, userID uuid.UUID) bool
}

// UseBuyers 只在启动装配时调用（不并发安全）。
func (s *Service) UseBuyers(b BuyerReader) { s.buyers = b }

// UseOfferGate 只在启动装配时调用（不并发安全）。
func (s *Service) UseOfferGate(g OfferGate) { s.offerGate = g }

// Offer 是发给用户端的一张展示券：券码和券面上用户要知道的规则，不带用量与后台字段。
type Offer struct {
	Code        string
	Name        string
	Face        Face
	MaxDiscount *decimal.Decimal
	MinOrder    decimal.Decimal
	PlanIDs     []uuid.UUID // 空为全部套餐
	ValidUntil  *time.Time
}

// audienceOf 判一个人对一张门槛为 minOrder 的券属于哪一类。
// 没付过钱的一律算新客（手里有试用、赠送的套餐也算）。
func audienceOf(b Buyer, minOrder decimal.Decimal) string {
	if !b.Paid {
		return AudienceNew
	}
	if len(b.Live) == 0 {
		return AudienceLapsed
	}
	for _, sub := range b.Live {
		if !sub.Monthly {
			return AudienceOther
		}
		if minOrder.IsPositive() && !sub.Amount.LessThan(minOrder) {
			return AudienceOther
		}
	}
	return AudienceMonthly
}

func displayOf(c model.Coupon) []string {
	on := map[string]bool{
		AudienceNew:     c.ShowNew,
		AudienceLapsed:  c.ShowLapsed,
		AudienceMonthly: c.ShowMonthly,
		AudienceOther:   c.ShowOther,
	}
	out := []string{}
	for _, a := range audienceOrder {
		if on[a] {
			out = append(out, a)
		}
	}
	return out
}

// Offers 返回现在该给这个用户看的展示券（最多 OffersMax 张，快到期的在前；永不为 nil）。
// 开关对这个账号关着、没有展示中的券时不读购买情况，直接回空。
func (s *Service) Offers(ctx context.Context, userID uuid.UUID) ([]Offer, error) {
	out := []Offer{}
	if s.offerGate == nil || s.buyers == nil {
		return nil, errs.Wrap(errs.Internal, errNotWired)
	}
	if !s.offerGate.OffersEnabled(ctx, userID) {
		return out, nil
	}
	rows, err := s.repo.DisplayedCoupons(ctx, s.now(), offerScan)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return out, nil
	}
	buyer, err := s.buyers.Buyer(ctx, userID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(rows))
	grouped := false
	for i, c := range rows {
		ids[i] = c.ID
		grouped = grouped || c.UserGroupID != nil
	}
	var groupID *uuid.UUID
	if grouped {
		users, err := s.needUsers()
		if err != nil {
			return nil, err
		}
		if groupID, err = users.UserGroupID(ctx, userID); err != nil {
			return nil, err
		}
	}
	used, err := s.repo.ActiveCountsByUser(ctx, ids, userID)
	if err != nil {
		return nil, err
	}
	plans, err := s.repo.PlanIDsByCoupons(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, c := range rows {
		if !slices.Contains(displayOf(c), audienceOf(buyer, c.MinOrderAmount)) {
			continue
		}
		if c.UserGroupID != nil && (groupID == nil || *groupID != *c.UserGroupID) {
			continue
		}
		if used[c.ID] >= int64(c.MaxRedemptionsPerUser) {
			continue
		}
		planIDs := plans[c.ID]
		if planIDs == nil {
			planIDs = []uuid.UUID{}
		}
		out = append(out, Offer{
			Code:        c.Code,
			Name:        c.Name,
			Face:        faceOf(c),
			MaxDiscount: c.MaxDiscount,
			MinOrder:    c.MinOrderAmount,
			PlanIDs:     planIDs,
			ValidUntil:  c.ValidUntil,
		})
		if len(out) == OffersMax {
			break
		}
	}
	return out, nil
}

// SetDisplay 后台改一张券的展示对象；audience 为空是不展示。没变不写、不审计；已删除的券当不存在。
func (s *Service) SetDisplay(ctx context.Context, id uuid.UUID, audience []string) error {
	var d repo.Display
	for _, a := range audience {
		switch a {
		case AudienceNew:
			d.New = true
		case AudienceLapsed:
			d.Lapsed = true
		case AudienceMonthly:
			d.Monthly = true
		case AudienceOther:
			d.Other = true
		default:
			return errs.Invalid(map[string]string{"audience": "展示对象只能是 new、lapsed、monthly、other"})
		}
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		c, found, err := s.repo.CouponForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if !found || c.DeletedAt != nil {
			return errs.New(errs.NotFound)
		}
		before := displayOf(c)
		c.ShowNew, c.ShowLapsed, c.ShowMonthly, c.ShowOther = d.New, d.Lapsed, d.Monthly, d.Other
		after := displayOf(c)
		if slices.Equal(before, after) {
			return nil
		}
		if err := s.repo.SetCouponDisplay(ctx, id, d); err != nil {
			return err
		}
		return s.audit.Write(ctx, auditsvc.Event{
			Action:       ActionDisplayChange,
			ResourceType: ResourceCoupon,
			ResourceID:   &id,
			Data:         map[string]any{"code": c.Code, "before": before, "after": after},
		})
	})
}
