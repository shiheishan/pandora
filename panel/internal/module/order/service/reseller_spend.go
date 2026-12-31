package service

// 分销等级（reseller.levels）要的「一段时间里净花了多少」：分销商实付的分销单，减去这些单被销毁退回的钱。
// 退款记账时只知道退给哪份订阅（reseller_refund，来源是订阅），这里把它摊回被退的单：那份订阅本周期的付费单
// （subscription 的 PeriodOrderIDsBySubscriptions，与销毁时算退款的基数同一批），从最新的一张往前摊，每张最多摊到它的实付。
// 剩余价值是没用掉的那一截，付费的先用、后买的最后用，所以先退的是最后买的那张。摊到哪张单，就从那张单所在的月份里减，
// 不管退款发生在哪个月：31 号开、1 号销毁，减的是 31 号那个月。

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/aegispanel/aegis/internal/module/order/model"
)

// ResellerNetSpend 是本人 [from, to) 建的分销单（channel = reseller，已付、已履约）的实付合计，减去其中被销毁退回、摊到这些单上的钱；
// 不小于 0（只读，不加锁；开、续时调用方已锁住分销商行，与销毁串行）。
func (s *Service) ResellerNetSpend(ctx context.Context, userID uuid.UUID, from, to time.Time) (decimal.Decimal, error) {
	spent, err := s.repo.ResellerSpentBetween(ctx, userID, from, to)
	if err != nil {
		return decimal.Zero, err
	}
	// 被退的单建在退款之前：退到 [from, to) 里的单的钱，只可能从 from 之后的退款里来
	refunds, err := s.repo.ResellerRefundsSince(ctx, userID, from)
	if err != nil || len(refunds) == 0 {
		return decimal.Max(spent, decimal.Zero), err
	}
	subIDs := make([]uuid.UUID, len(refunds))
	for i, r := range refunds {
		subIDs[i] = r.SubscriptionID
	}
	period, err := s.subs.PeriodOrderIDsBySubscriptions(ctx, subIDs)
	if err != nil {
		return decimal.Zero, err
	}
	var ids []uuid.UUID
	for _, l := range period {
		ids = append(ids, l...)
	}
	rows, err := s.repo.OrdersByIDs(ctx, ids)
	if err != nil {
		return decimal.Zero, err
	}
	byID := make(map[uuid.UUID]model.Order, len(rows))
	for _, o := range rows {
		byID[o.ID] = o
	}
	back := decimal.Zero
	for _, r := range refunds {
		back = back.Add(refundIn(r.Amount, period[r.SubscriptionID], byID, from, to))
	}
	return decimal.Max(spent.Sub(back), decimal.Zero), nil
}

// refundIn 把一份订阅的退款 amount 从它本周期最新的付费单往前摊（每张最多摊到实付），返回摊到 [from, to) 建的分销单上的部分。
// 只摊已付、已履约的单；摊不完的（本周期的单都摊满了，不该出现）不算进任何月份。
func refundIn(amount decimal.Decimal, orderIDs []uuid.UUID, byID map[uuid.UUID]model.Order, from, to time.Time) decimal.Decimal {
	list := make([]model.Order, 0, len(orderIDs))
	for _, id := range orderIDs {
		if o, ok := byID[id]; ok && (o.Status == StatusPaid || o.Status == StatusFulfilled) {
			list = append(list, o)
		}
	}
	// 新的在前；同一时刻按 id（uuidv7）倒序
	slices.SortFunc(list, func(a, b model.Order) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return slices.Compare(b.ID[:], a.ID[:])
	})
	left, in := amount, decimal.Zero
	for _, o := range list {
		if !left.IsPositive() {
			break
		}
		// 每张最多摊到它进了退款基数的那部分（change_basis 的 paidPart）：分站单只算拿货价，利润不随销毁退回
		paid := o.SubtotalAmount.Sub(o.DiscountAmount).Sub(o.WaivedAmount)
		if o.ShopCost != nil {
			paid = *o.ShopCost
		}
		share := decimal.Min(left, decimal.Max(paid, decimal.Zero))
		left = left.Sub(share)
		if o.Channel == ChannelReseller && !o.CreatedAt.Before(from) && o.CreatedAt.Before(to) {
			in = in.Add(share)
		}
	}
	return in
}
