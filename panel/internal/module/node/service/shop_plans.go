package service

import (
	"context"

	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/google/uuid"
)

// ShopSubscriptions 只读取买家自己的套餐，不扫描全站订阅。
type ShopSubscriptions interface {
	ByUser(context.Context, uuid.UUID) (subsvc.UserSubscriptions, error)
}

// UseShopSubscriptions 在启动时装配商品的套餐资格读取面。
func (s *Service) UseShopSubscriptions(subs ShopSubscriptions) { s.shopSubs = subs }

func (s *Service) shopPlanIDs(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]bool, error) {
	if s.shopSubs == nil {
		return nil, errs.New(errs.Unavailable)
	}
	subs, err := s.shopSubs.ByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	ids := make(map[uuid.UUID]bool)
	for _, sub := range subs.Subscriptions {
		if sub.State == subsvc.StateLive {
			ids[sub.PlanID] = true
		}
	}
	return ids, nil
}
