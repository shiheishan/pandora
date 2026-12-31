package app

import (
	"context"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	ordersvc "github.com/aegispanel/aegis/internal/module/order/service"
	promosvc "github.com/aegispanel/aegis/internal/module/promo/service"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/google/uuid"
)

// 本文件是 promo 的用户端展示券要的两个适配器（promo 的 CatalogReader 适配在 adapters.go）。

// promoBuyers 把 order 的「付过钱没有」与 subscription 的生效订阅价格拼成 promo 判展示券对象要的购买情况。
type promoBuyers struct {
	orders *ordersvc.Service
	subs   *subsvc.Service
}

var _ promosvc.BuyerReader = promoBuyers{}

// Buyer 取用户的购买情况：付过钱没有，生效中的订阅各自是不是按 1 个月一期付的、这一期付多少。
func (a promoBuyers) Buyer(ctx context.Context, userID uuid.UUID) (promosvc.Buyer, error) {
	paid, err := a.orders.HasPaidOrder(ctx, userID)
	if err != nil {
		return promosvc.Buyer{}, err
	}
	prices, err := a.subs.LivePrices(ctx, userID)
	if err != nil {
		return promosvc.Buyer{}, err
	}
	live := make([]promosvc.LiveSub, len(prices))
	for i, p := range prices {
		live[i] = promosvc.LiveSub{
			Monthly: p.Interval == catalogsvc.IntervalMonth && p.IntervalCount == 1,
			Amount:  p.Amount,
		}
	}
	return promosvc.Buyer{Paid: paid, Live: live}, nil
}

// promoOfferGate 把发布开关 release.marketing.coupon_offers（按账号读）适配成 promo 的 OfferGate。
type promoOfferGate struct{ s *settingssvc.Service }

var _ promosvc.OfferGate = promoOfferGate{}

// OffersEnabled 报告展示券对这个账号开没开。读开关出错按关：展示券只是多给一个入口，读不到就当没有，不让页面因它报错。
func (a promoOfferGate) OffersEnabled(ctx context.Context, userID uuid.UUID) bool {
	on, err := a.s.SwitchEnabledFor(ctx, settingssvc.SwitchReleaseCouponOffers, userID)
	return err == nil && on
}
