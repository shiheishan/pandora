package service

// 独立节点绑订阅（用户 2026-11-11 定）：一条授权只绑用户的一份订阅，只有这一份的线路与名单里有这个节点，流量记在它上面。
// 买的时候选一份（默认当前那份），之后用户可以自己改绑；只能绑同一个套餐的（节点挂在哪些套餐的商品下，就只能绑这些套餐的订阅；
// 没有商品或有没挂套餐的旧商品时不限套餐），而且要是生效中的订阅套餐（一次性套餐不算）。
// 绑的那份到期、停用、流量用完时节点暂停（名单里没有它），等用户改绑；系统不自动换绑。

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	"github.com/aegispanel/aegis/internal/module/node/model"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 我的独立节点的状态（门户显示）。
const (
	// MyGrantActive 节点在用：授权有效、绑的那份可用
	MyGrantActive = "active"
	// MyGrantPaused 授权还在，但没绑、或绑的那份到期 / 停用 / 不是订阅套餐：节点暂停，等改绑
	MyGrantPaused = "paused"
	// MyGrantEnded 授权已到期或被收回
	MyGrantEnded = "ended"
)

// MyGrant 是门户「我的独立节点」的一项。
type MyGrant struct {
	ID             uuid.UUID
	NodeName       string
	SubscriptionID *uuid.UUID
	State          string
	Source         string
	ExpiresAt      *time.Time
	// CanRebind 为真表示用户自己能改绑（授权有效、名下有别的合格的订阅）
	CanRebind bool
	// BindTargets 是能改绑过去的订阅 id（不含现在绑的那份）
	BindTargets []uuid.UUID
}

// errBindNotEligible 是要绑的那份不合格：门户原话（不写「订阅」）。
func errBindNotEligible(msg string) *errs.Error {
	e := errs.Newf(errs.ValidationFailed, msg)
	e.Fields = map[string]string{"subscription_id": msg}
	return e
}

// bindPlans 是这个节点能绑哪些套餐的订阅：open 为真不限套餐。
func (s *Service) bindPlans(ctx context.Context, nodeID uuid.UUID) (map[uuid.UUID]bool, bool, error) {
	plans, open, err := s.repo.NodeProductPlans(ctx, nodeID)
	if err != nil {
		return nil, false, err
	}
	set := make(map[uuid.UUID]bool, len(plans))
	for _, p := range plans {
		set[p] = true
	}
	return set, open, nil
}

// bindable 报告这份订阅能不能绑这个节点：生效中、订阅套餐、套餐在节点能绑的范围里。
func bindable(sum subsvc.Summary, plans map[uuid.UUID]bool, open bool) bool {
	return sum.State == subsvc.StateLive && sum.PlanKind == catalogsvc.KindSubscription && (open || plans[sum.PlanID])
}

// serving 报告这份订阅此刻能不能用节点：生效中且流量没用完（与 subscription.ServingSubscriptions 进名单的口径一致；管理员豁免这里不管）。
func serving(sum subsvc.Summary) bool {
	if sum.State != subsvc.StateLive {
		return false
	}
	return sum.TrafficLimit == nil || sum.TrafficUsed < *sum.TrafficLimit+sum.TrafficBonus
}

// bindTargetsFor 是用户名下能绑这个节点的订阅（按到期晚的在前）。
func (s *Service) bindTargetsFor(ctx context.Context, userID, nodeID uuid.UUID) ([]subsvc.Summary, error) {
	if s.shopSubs == nil {
		return nil, errs.New(errs.Unavailable)
	}
	plans, open, err := s.bindPlans(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	us, err := s.shopSubs.ByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	var out []subsvc.Summary
	for _, sum := range us.Subscriptions {
		if bindable(sum, plans, open) {
			out = append(out, sum)
		}
	}
	slices.SortStableFunc(out, func(a, b subsvc.Summary) int { return b.PeriodEnd.Compare(a.PeriodEnd) })
	return out, nil
}

// PurchaseBindTarget 定一次购买（新买）落到哪一份：requested 非空时校验它属于买家、合格（同时满足商品所属套餐）；
// 为空时取第一份合格的（到期最晚的）。productPlan 是商品挂的套餐（旧商品为 nil）。没有合格的回 Conflict。
func (s *Service) PurchaseBindTarget(ctx context.Context, userID, nodeID uuid.UUID, productPlan, requested *uuid.UUID) (uuid.UUID, error) {
	targets, err := s.bindTargetsFor(ctx, userID, nodeID)
	if err != nil {
		return uuid.Nil, err
	}
	ok := func(sum subsvc.Summary) bool { return productPlan == nil || sum.PlanID == *productPlan }
	if requested != nil && *requested != uuid.Nil {
		for _, sum := range targets {
			if sum.ID == *requested && ok(sum) {
				return sum.ID, nil
			}
		}
		return uuid.Nil, errBindNotEligible("这一份不能放这个节点：要选正在用的、按时长计费的那份套餐")
	}
	for _, sum := range targets {
		if ok(sum) {
			return sum.ID, nil
		}
	}
	return uuid.Nil, errShopNeedsTimedPlan
}

// MyGrants 列出用户自己的独立节点：有效的在前（再按到期晚的在前），带每条能改绑去哪几份。只列有效的与 30 天内结束的。
func (s *Service) MyGrants(ctx context.Context, userID uuid.UUID) ([]MyGrant, error) {
	if s.shopSubs == nil {
		return nil, errs.New(errs.Unavailable)
	}
	rows, err := s.repo.ListGrantsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	us, err := s.shopSubs.ByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]subsvc.Summary, len(us.Subscriptions))
	for _, sum := range us.Subscriptions {
		byID[sum.ID] = sum
	}
	now := s.now()
	out := []MyGrant{}
	seen := map[uuid.UUID]bool{}
	for _, r := range rows {
		g := r.NodeGrant
		live := g.Status == GrantActive && (g.ExpiresAt == nil || g.ExpiresAt.After(now))
		if !live {
			end := g.UpdatedAt
			if g.ExpiresAt != nil {
				end = *g.ExpiresAt
			}
			// 同一节点已有更新的一条（续买后旧的收口）或结束超过 30 天的不列
			if seen[g.NodeID] || now.Sub(end) > 30*24*time.Hour {
				continue
			}
		}
		seen[g.NodeID] = true
		it := MyGrant{ID: g.ID, NodeName: r.NodeName, SubscriptionID: g.SubscriptionID, Source: g.Source, ExpiresAt: g.ExpiresAt, BindTargets: []uuid.UUID{}}
		switch {
		case !live:
			it.State = MyGrantEnded
		case g.SubscriptionID != nil && serving(byID[*g.SubscriptionID]):
			it.State = MyGrantActive
		default:
			it.State = MyGrantPaused
		}
		if live {
			plans, open, err := s.bindPlans(ctx, g.NodeID)
			if err != nil {
				return nil, err
			}
			for _, sum := range us.Subscriptions {
				if bindable(sum, plans, open) && (g.SubscriptionID == nil || sum.ID != *g.SubscriptionID) {
					it.BindTargets = append(it.BindTargets, sum.ID)
				}
			}
			it.CanRebind = len(it.BindTargets) > 0
		}
		out = append(out, it)
	}
	slices.SortStableFunc(out, func(a, b MyGrant) int {
		if (a.State == MyGrantEnded) != (b.State == MyGrantEnded) {
			if a.State == MyGrantEnded {
				return 1
			}
			return -1
		}
		return 0
	})
	return out, nil
}

// BindMyGrant 门户改绑：把自己的一条有效授权绑到名下另一份合格的订阅。已经绑在这一份上直接返回（不写审计）。
func (s *Service) BindMyGrant(ctx context.Context, userID, grantID, subscriptionID uuid.UUID) error {
	if s.shopSubs == nil {
		return errs.New(errs.Unavailable)
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		g, ok, err := s.repo.LockGrant(ctx, grantID)
		if err != nil {
			return err
		}
		if !ok || g.UserID != userID {
			return errs.New(errs.NotFound)
		}
		if g.Status != GrantActive || (g.ExpiresAt != nil && !g.ExpiresAt.After(s.now())) {
			return errs.Newf(errs.Conflict, "这个节点已经到期了，续费后再换")
		}
		if g.SubscriptionID != nil && *g.SubscriptionID == subscriptionID {
			return nil
		}
		targets, err := s.bindTargetsFor(ctx, userID, g.NodeID)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(targets, func(sum subsvc.Summary) bool { return sum.ID == subscriptionID }) {
			return errBindNotEligible("这一份不能放这个节点：要选正在用的、按时长计费、同一个套餐的那份")
		}
		return s.rebindLocked(ctx, g, subscriptionID, "node.grant_rebind")
	})
}

// rebindLocked 写改绑、审计、推名单纪元（调用方已锁授权行并校验过目标）。
func (s *Service) rebindLocked(ctx context.Context, g model.NodeGrant, subscriptionID uuid.UUID, action string) error {
	if err := s.repo.SetGrantSubscription(ctx, g.ID, subscriptionID, s.now()); err != nil {
		return grantMapDBErr(err)
	}
	data := grantAuditData(&g, "")
	data["from_subscription_id"] = idOrNil(g.SubscriptionID)
	data["to_subscription_id"] = subscriptionID.String()
	if err := s.audit.Write(ctx, auditsvc.Event{Action: action, ResourceType: "user", ResourceID: &g.UserID, Data: data}); err != nil {
		return err
	}
	s.MarkUsersChanged(ctx)
	return nil
}

func idOrNil(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

// checkAdminBind 后台给授权指定订阅：只要属于这个用户、还没彻底停用（管理员可以绑一次性或已到期的，按自己的判断）。
func (s *Service) checkAdminBind(ctx context.Context, userID uuid.UUID, subscriptionID *uuid.UUID) error {
	if subscriptionID == nil {
		return nil
	}
	if s.shopSubs == nil {
		return errs.New(errs.Unavailable)
	}
	us, err := s.shopSubs.ByUser(ctx, userID)
	if err != nil {
		return err
	}
	for _, sum := range us.Subscriptions {
		if sum.ID == *subscriptionID {
			if sum.State == subsvc.StateEnded {
				return inventoryInvalid("subscription_id", "这一份已经停用，不能再绑")
			}
			return nil
		}
	}
	return inventoryInvalid("subscription_id", "这一份不是这个用户的")
}
