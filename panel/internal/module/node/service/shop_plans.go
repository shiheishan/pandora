package service

import (
	"context"
	"slices"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/google/uuid"
)

// ShopSubscriptions 是商品要的订阅侧读写面：买家自己的套餐（不扫描全站订阅）、他在节点上的独立节点授权，以及付款后的履约。
// 授权表属 subscription（2026-11-12 迁过去），这里只经它的 service 读写。*subsvc.Service 满足。
type ShopSubscriptions interface {
	ByUser(context.Context, uuid.UUID) (subsvc.UserSubscriptions, error)
	// HeldNodeGrants 是买家此刻持有的有效授权：节点 id → 持有情况
	HeldNodeGrants(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]subsvc.HeldNodeGrant, error)
	// NodeGrantHolding 是买家在这个节点上的有效授权（加行锁；到期未翻状态的当没有）
	NodeGrantHolding(ctx context.Context, nodeID, userID uuid.UUID) (subsvc.HeldNodeGrant, bool, error)
	// ApplyNodePurchase 是付款后的履约：新建或顺延授权
	ApplyNodePurchase(ctx context.Context, in subsvc.NodePurchase) error
}

// UseShopSubscriptions 在启动时装配商品的套餐资格读取面。
func (s *Service) UseShopSubscriptions(subs ShopSubscriptions) { s.shopSubs = subs }

// shopPlanIDs 是买家手里生效中的订阅套餐（按时间算的）。一次性套餐不算（用户 2026-11-11 定）：
// 授权的节点只在买家有可服务的订阅时才进名单与订阅，一次性套餐流量用完就移出名单，买了也用不上。
func (s *Service) shopPlanIDs(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]bool, error) {
	live, err := s.shopLiveSubs(ctx, userID)
	if err != nil {
		return nil, err
	}
	return planSet(live), nil
}

// shopLiveSubs 是买家手里生效中的订阅套餐那几份（一次读完，ShopList 用它同时判资格与给每个商品的可选份）。
func (s *Service) shopLiveSubs(ctx context.Context, userID uuid.UUID) ([]subsvc.Summary, error) {
	if s.shopSubs == nil {
		return nil, errs.New(errs.Unavailable)
	}
	subs, err := s.shopSubs.ByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	var out []subsvc.Summary
	for _, sub := range subs.Subscriptions {
		if sub.State == subsvc.StateLive && sub.PlanKind == catalogsvc.KindSubscription {
			out = append(out, sub)
		}
	}
	return out, nil
}

func planSet(live []subsvc.Summary) map[uuid.UUID]bool {
	ids := make(map[uuid.UUID]bool, len(live))
	for _, sub := range live {
		ids[sub.PlanID] = true
	}
	return ids
}

// shopTargets 是新买这个商品时能放进的那几份（到期晚的在前）：商品挂了套餐只能是那个套餐的；
// 没挂套餐的旧商品所在节点不限套餐（与 subscription 的 NodeBindTarget 同口径，不用再按节点查商品）。
func shopTargets(live []subsvc.Summary, planID *uuid.UUID) []uuid.UUID {
	sorted := slices.Clone(live)
	slices.SortStableFunc(sorted, func(a, b subsvc.Summary) int { return b.PeriodEnd.Compare(a.PeriodEnd) })
	out := []uuid.UUID{}
	for _, sub := range sorted {
		if planID == nil || sub.PlanID == *planID {
			out = append(out, sub.ID)
		}
	}
	return out
}

// shopEligible 报告买家能不能买这个商品：要有生效的订阅套餐；商品挂了套餐时还得正好是那个套餐。
// 没挂套餐的旧商品也要求有生效的订阅套餐，不限是哪一个。
func shopEligible(allowed map[uuid.UUID]bool, planID *uuid.UUID) bool {
	if planID == nil {
		return len(allowed) > 0
	}
	return allowed[*planID]
}
