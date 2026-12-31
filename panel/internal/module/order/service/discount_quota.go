package service

// 分销商折扣额度（00265、00266）：管理员给分销商发的「按某个折扣买多少原价」，分销开、续、礼品卡兑换、分站拿货价都先吃它。
// 额度归 reseller（发了什么、停没停，reseller 读出生效中的、按先用哪笔排好传进来），用了多少归这里（order_discount_quota_uses）。
// 调用方都已锁住分销商行（reseller 的 lockActive），同一个分销商的扣额度串行；报价不加锁、不写库。
//
// 一单跨过额度边界时拆开算：额度剩多少原价，就有多少按额度折扣，其余按平时折扣，整单只截一次分。
// 例：原价 10.00，额度剩 4.00（5 折），平时 7 折：4.00 × 0.5 + 6.00 × 0.7 = 6.20，用掉 4.00，额度到 0。
// 这样额度正好用到 0，不多用也不剩零头，每张单记着从哪笔额度用了多少原价。

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/aegispanel/aegis/internal/module/order/repo"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/money"
)

// DiscountQuota 是分销商一笔生效中的折扣额度（没过期、没停用），按先用哪笔排好（reseller 按到期先后排）。
type DiscountQuota struct {
	ID         uuid.UUID
	DiscountBP int
	// Amount 是这笔额度的原价合计；已用多少由这里按用量表算
	Amount decimal.Decimal
}

// QuotaUsage 是一笔额度的用量（reseller 的后台与分销中心显示剩余用）。
type QuotaUsage = repo.QuotaUsage

// DiscountQuotaUsages 读这几笔额度的用量（只读）；没用过的不在结果里。
func (s *Service) DiscountQuotaUsages(ctx context.Context, quotaIDs []uuid.UUID) (map[uuid.UUID]QuotaUsage, error) {
	rows, err := s.repo.QuotaUsages(ctx, quotaIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]QuotaUsage, len(rows))
	for _, r := range rows {
		out[r.QuotaID] = r
	}
	return out, nil
}

// quotaSlot 是池子里一笔额度此刻还剩的原价。
type quotaSlot struct {
	id   uuid.UUID
	bp   int
	left decimal.Decimal
}

// quotaTake 是一单从一笔额度用了多少原价。
type quotaTake struct {
	quotaID uuid.UUID
	bp      int
	list    decimal.Decimal
}

// quotaPool 是一次建单（或一批）里可用的额度；nil 或空池按平时折扣算。
type quotaPool struct{ slots []quotaSlot }

// loadQuotaPool 按已用量算每笔额度还剩多少。没有额度时不读库（开关关着时 reseller 不传额度）。
// 折扣不比平时更优惠的额度不用（用了只会多收钱）。
func (s *Service) loadQuotaPool(ctx context.Context, quotas []DiscountQuota, normalBP int) (*quotaPool, error) {
	if len(quotas) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(quotas))
	for i, q := range quotas {
		ids[i] = q.ID
	}
	used, err := s.DiscountQuotaUsages(ctx, ids)
	if err != nil {
		return nil, err
	}
	normal := clampBP(normalBP)
	p := &quotaPool{}
	for _, q := range quotas {
		if clampBP(q.DiscountBP) <= normal {
			continue
		}
		if left := q.Amount.Sub(used[q.ID].Used); left.IsPositive() {
			p.slots = append(p.slots, quotaSlot{id: q.ID, bp: clampBP(q.DiscountBP), left: left})
		}
	}
	return p, nil
}

// clampBP 把折扣收在 0–ResellerDiscountBPMax（同 resellerPrice）。
func clampBP(bp int) int { return min(max(bp, 0), settingssvc.ResellerDiscountBPMax) }

// price 是原价 list 这一份的分销价，并从池里扣掉用到的额度（报价用的是一次性的池，扣了也不落库）。
// 没用到额度时就是 resellerPrice(list, normalBP)，与没有额度时逐分相同。
func (p *quotaPool) price(list decimal.Decimal, normalBP int) (decimal.Decimal, []quotaTake) {
	if p == nil || !list.IsPositive() {
		return resellerPrice(list, normalBP), nil
	}
	rest := list
	var takes []quotaTake
	num := decimal.Zero
	for i := range p.slots {
		sl := &p.slots[i]
		if !rest.IsPositive() {
			break
		}
		if !sl.left.IsPositive() {
			continue
		}
		take := decimal.Min(rest, sl.left)
		sl.left = sl.left.Sub(take)
		rest = rest.Sub(take)
		num = num.Add(take.Mul(decimal.NewFromInt(int64(bpScale - sl.bp))))
		takes = append(takes, quotaTake{quotaID: sl.id, bp: sl.bp, list: take})
	}
	if len(takes) == 0 {
		return resellerPrice(list, normalBP), nil
	}
	num = num.Add(rest.Mul(decimal.NewFromInt(int64(bpScale - clampBP(normalBP)))))
	return num.Div(decimal.NewFromInt(bpScale)).Truncate(2), takes
}

// saveQuotaTakes 把一单的额度用量记下（建单同一事务）。
func (s *Service) saveQuotaTakes(ctx context.Context, orderID uuid.UUID, takes []quotaTake) error {
	if len(takes) == 0 {
		return nil
	}
	rows := make([]repo.DiscountQuotaUse, len(takes))
	for i, t := range takes {
		rows[i] = repo.DiscountQuotaUse{OrderID: orderID, QuotaID: t.quotaID, DiscountBP: t.bp, ListAmount: t.list, ReturnedAmount: decimal.Zero}
	}
	return s.repo.InsertQuotaUses(ctx, rows)
}

// quotaListTotal 是几单合计用了多少原价的额度（审计用）。
func quotaListTotal(takes ...[]quotaTake) decimal.Decimal {
	sum := decimal.Zero
	for _, ts := range takes {
		for _, t := range ts {
			sum = sum.Add(t.list)
		}
	}
	return sum
}

// returnQuotaUses 在销毁一份分销订阅时把本期那几单用的额度按实退比例还回去：全额退的全还，按用量折的按 refund ÷ paid 还
// （向零截到分，宁可少还）；没退钱的不还。本期之前的单已经用掉，不还。已还过的行不再改（销毁只有一次，带旧值条件兜底）。
func (s *Service) returnQuotaUses(ctx context.Context, subID uuid.UUID, refund, paid decimal.Decimal) error {
	if !refund.IsPositive() || !paid.IsPositive() {
		return nil
	}
	ids, err := s.subs.PeriodOrderIDsBySubscriptions(ctx, []uuid.UUID{subID})
	if err != nil {
		return err
	}
	uses, err := s.repo.QuotaUsesByOrders(ctx, ids[subID])
	if err != nil || len(uses) == 0 {
		return err
	}
	num, den := money.MustCents(decimal.Min(refund, paid)), money.MustCents(paid)
	for _, u := range uses {
		back := money.MulRatio(u.ListAmount, num, den)
		if !back.IsPositive() || u.ReturnedAmount.IsPositive() {
			continue
		}
		if _, err := s.repo.ReturnQuotaUse(ctx, u.OrderID, u.QuotaID, back); err != nil {
			return err
		}
	}
	return nil
}
