package service

// 独立节点购买（V-84 二期）：用户在门户买一个节点商品，付款后节点授权给他自己、加进他的订阅线路。
// 买家须同时有生效的套餐订阅（独立节点是套餐之外的补充）；不能赠送、不用优惠券、不自动退款（用户 2026-11-05 定）。
// 续费（买家已有这个节点的有效授权）在原到期日上顺延一个周期。商品下架后到账的待付单不开通，钱转余额（与套餐归档同一条路）。

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	idemsvc "github.com/aegispanel/aegis/internal/module/idempotency/service"
	nodesvc "github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/module/order/model"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// NodeShop 是 order 用到的 node service 的面：下单取价、报价、履约落授权、付款时查商品是否已下架。
type NodeShop interface {
	PurchaseOffer(ctx context.Context, userID, priceID uuid.UUID, lock bool) (nodesvc.PurchaseOffer, error)
	ProductOffers(ctx context.Context, userID, productID uuid.UUID) ([]nodesvc.PurchaseOffer, error)
	ApplyPurchase(ctx context.Context, in nodesvc.PurchaseApply) error
	ProductArchived(ctx context.Context, productID uuid.UUID) (bool, error)
	PurchaseBindTarget(ctx context.Context, userID, nodeID uuid.UUID, productPlan, requested *uuid.UUID) (uuid.UUID, error)
}

var _ NodeShop = (*nodesvc.Service)(nil)

// UseNodeShop 注入独立节点商品口；只在启动装配时调用（不并发安全）。
func (s *Service) UseNodeShop(n NodeShop) { s.nodes = n }

var (
	errNodeShopMissing = fmt.Errorf("order: 独立节点商品口未装配")
	// ErrCouponNotForNode 是节点购买带了优惠码：二期不支持，明说，免得用户以为折扣生效了。
	ErrCouponNotForNode = errs.Newf(errs.ValidationFailed, "购买独立节点暂不支持优惠码")
	// ErrNodeNeedsSubscription 是买家没有生效中的套餐订阅：独立节点只在订阅里下发，先买套餐。
	ErrNodeNeedsSubscription = needSubscription()
)

func needSubscription() *errs.Error {
	e := errs.Newf(errs.Conflict, "购买独立节点需要先有一份生效中的套餐订阅，请先购买套餐")
	e.Fields = map[string]string{"reason": "need_subscription"}
	return e
}

// requireLiveSubscription 买家手里没有生效中的订阅时回 ErrNodeNeedsSubscription。
func (s *Service) requireLiveSubscription(ctx context.Context, userID uuid.UUID) error {
	us, err := s.subs.ByUser(ctx, userID)
	if err != nil {
		return err
	}
	for _, sum := range us.Subscriptions {
		if sum.State == subsvc.StateLive {
			return nil
		}
	}
	return ErrNodeNeedsSubscription
}

// pendingNodeOrderConflict 同一个节点商品已有待付单：继续付款或取消后再买。
func (s *Service) pendingNodeOrderConflict(ctx context.Context, userID, productID uuid.UUID, name string, now time.Time) error {
	pending, ok, err := s.repo.PendingNodeOrder(ctx, userID, productID)
	if err != nil || !ok {
		return err
	}
	lapsed := !pending.ExpiresAt.After(now)
	msg := "你有一张还没付款的「" + name + "」订单，继续付款或取消后再买"
	if lapsed {
		msg = "你有一张已超过付款期限的「" + name + "」订单，取消后再买"
	}
	e := errs.Newf(errs.OrderPending, msg)
	e.Fields = map[string]string{"order_id": pending.ID.String()}
	if lapsed {
		e.Fields["lapsed"] = "true"
	}
	return e
}

func nodeOrderItem(o nodesvc.PurchaseOffer) *model.Item {
	pid, prid := o.ProductID, o.PriceID
	interval, count := o.Interval, o.IntervalCount
	return &model.Item{
		NodeProductID:         &pid,
		NodePriceID:           &prid,
		SnapshotName:          o.ProductName,
		SnapshotInterval:      &interval,
		SnapshotIntervalCount: &count,
		Quantity:              1,
		UnitAmount:            o.Amount,
		LineAmount:            o.Amount,
	}
}

// quoteNodeLines 独立节点报价：商品每个在售价格档一条；续费从原授权到期日起算，否则从现在起算。
func quoteNodeLines(ctx context.Context, s *Service, userID uuid.UUID, in QuoteInput, now time.Time) ([]Quote, error) {
	if s.nodes == nil {
		return nil, errNodeShopMissing
	}
	if in.NodeProductID == nil || *in.NodeProductID == uuid.Nil {
		return nil, errs.Invalid(map[string]string{"node_product_id": "必填"})
	}
	if err := s.requireLiveSubscription(ctx, userID); err != nil {
		return nil, err
	}
	offers, err := s.nodes.ProductOffers(ctx, userID, *in.NodeProductID)
	if err != nil {
		return nil, err
	}
	if len(offers) > 0 {
		if err := s.pendingNodeOrderConflict(ctx, userID, offers[0].ProductID, offers[0].ProductName, now); err != nil {
			return nil, err
		}
	}
	var couponErr *string
	if in.CouponCode != "" {
		msg := ErrCouponNotForNode.Message
		couponErr = &msg
	}
	out := make([]Quote, 0, len(offers))
	for _, o := range offers {
		base := now
		if o.Renewal && o.CurrentEnd != nil && o.CurrentEnd.After(now) {
			base = *o.CurrentEnd
		}
		end := subsvc.PeriodEndFor(base, subsvc.PriceSnapshot{Interval: o.Interval, IntervalCount: o.IntervalCount})
		ps, pe := base, end
		priceID, productID := o.PriceID, o.ProductID
		q := Quote{
			NodeProductID: &productID,
			PriceID:       &priceID,
			Interval:      o.Interval,
			IntervalCount: o.IntervalCount,
			Subtotal:      o.Amount,
			Credit:        decimal.Zero,
			Refund:        decimal.Zero,
			Discount:      decimal.Zero,
			CouponError:   couponErr,
			PeriodStart:   &ps,
			PeriodEnd:     &pe,
		}
		if o.Renewal {
			q.PreviousEnd = o.CurrentEnd
		}
		q.Total = OrderTotal(q.Subtotal, q.Discount, decimal.Zero)
		out = append(out, q)
	}
	return out, nil
}

// CreateNodeOrder 门户买（或续）一个独立节点。
func (s *Service) CreateNodeOrder(ctx context.Context, in NodeOrderInput) (Created, error) {
	if s.nodes == nil {
		return Created{}, errNodeShopMissing
	}
	userID, err := portalUser(ctx)
	if err != nil {
		return Created{}, err
	}
	p, err := principal(ctx)
	if err != nil {
		return Created{}, err
	}
	actor := actorFrom(p)
	if err := rejectNUL("coupon_code", in.CouponCode); err != nil {
		return Created{}, err
	}
	var created Created
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		if err := s.rejectDeleted(ctx, userID); err != nil {
			return err
		}
		now := s.clock()
		if err := s.requireLiveSubscription(ctx, userID); err != nil {
			return err
		}
		offer, err := s.nodes.PurchaseOffer(ctx, userID, in.PriceID, true)
		if err != nil {
			return err
		}
		if err := s.pendingNodeOrderConflict(ctx, userID, offer.ProductID, offer.ProductName, now); err != nil {
			return err
		}
		// 节点放进哪一份：续费沿用原来绑的那份；新买或原来没绑的，按用户选的（没选取到期最晚的合格那份）
		target := offer.BoundSubscription
		if !offer.Renewal || target == nil {
			sub, err := s.nodes.PurchaseBindTarget(ctx, userID, offer.NodeID, offer.PlanID, in.SubscriptionID)
			if err != nil {
				return err
			}
			target = &sub
		}
		created, _, err = s.place(ctx, draft{
			Kind:           KindNode,
			UserID:         userID,
			Subtotal:       offer.Amount,
			SubscriptionID: target,
			Item:           nodeOrderItem(offer),
			Checkout:       in.Checkout,
			Actor:          actor,
			AuditAction:    ActionOrderCreated,
			AuditData: map[string]any{
				"node_product": offer.ProductID.String(),
				"node":         offer.NodeID.String(),
				"renewal":      offer.Renewal,
				"subscription": target.String(),
			},
		})
		if err != nil {
			return err
		}
		return s.completeCreate(ctx, created.OrderID, func() (idemsvc.Response, error) {
			if in.Reply == nil {
				return idemsvc.Response{}, nil
			}
			return in.Reply(created)
		})
	})
	if err != nil {
		return Created{}, err
	}
	return created, nil
}

// fulfilNode 节点购买单的履约：把节点授权给买家（新建授权或在原到期日上顺延一个周期）。
func (s *Service) fulfilNode(ctx context.Context, o model.Order, at time.Time) error {
	if s.nodes == nil {
		return errNodeShopMissing
	}
	it, err := s.onlyItem(ctx, o)
	if err != nil {
		return err
	}
	if it.NodeProductID == nil || it.SnapshotInterval == nil || it.SnapshotIntervalCount == nil {
		return fmt.Errorf("order: 节点购买订单行缺商品或周期 %s", o.ID)
	}
	return s.nodes.ApplyPurchase(ctx, nodesvc.PurchaseApply{
		UserID:        o.UserID,
		ProductID:     *it.NodeProductID,
		OrderID:       o.ID,
		OrderNo:       o.OrderNo,
		Interval:      *it.SnapshotInterval,
		IntervalCount: *it.SnapshotIntervalCount,
		PaidAt:        at,
		// 订单上记的是下单时选的那份；迁移 00143 之前下的单为空，履约时续费不动绑定、新建授权先不绑
		SubscriptionID: o.SubscriptionID,
	})
}
