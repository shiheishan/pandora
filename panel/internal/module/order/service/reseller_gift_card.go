package service

// 分销礼品卡的报价（功能来源 PR #228）：开卡时给参考价，兑换时按原档复核后交 OpenResellerBatch 开通扣款。

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
)

// GiftQuote 是分销礼品卡的单份报价，不建单、不扣款。
type GiftQuote struct {
	PriceID      uuid.UUID
	UnitPrice    decimal.Decimal
	PlanName     string
	TrafficLimit *int64
	Permanent    bool
}

// GiftQuote 开卡时只认所选在售价；兑换时 current 为真，按原档报价，交 OpenResellerBatch 锁定复核。
func (s *Service) GiftQuote(ctx context.Context, owner, planID, priceID uuid.UUID, discountBP int, current bool) (GiftQuote, error) {
	offer, err := s.catalog.Offer(ctx, priceID, catalogsvc.OfferRequest{
		Use: catalogsvc.UseNew, UserID: &owner, PlanID: &planID, CurrentTier: current, Now: s.clock(),
	})
	if err != nil {
		return GiftQuote{}, err
	}
	p := offer.Price
	return GiftQuote{
		PriceID:      p.ID,
		UnitPrice:    resellerPrice(p.UnitAmount, discountBP),
		PlanName:     offer.Plan.Name,
		TrafficLimit: offer.Version.TrafficLimit(),
		Permanent:    p.BillingInterval == catalogsvc.IntervalOneTime && p.ValidityDays == nil,
	}, nil
}
