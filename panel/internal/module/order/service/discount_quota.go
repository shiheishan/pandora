package service

// 分销商折扣额度（00265、00266）：管理员给分销商发的「按某个折扣买多少原价」，分销开、续、礼品卡兑换、分站拿货价都先吃它。
// 额度归 reseller（发了什么、停没停，reseller 读出生效中的、按先用哪笔排好传进来），用了多少归这里（order_discount_quota_uses）。
// 调用方都已锁住分销商行（reseller 的 lockActive），同一个分销商的扣额度串行；报价不加锁、不写库。
//
// 一单跨过额度边界时拆开算：额度剩多少原价，就有多少按额度折扣，其余按平时折扣，整单只截一次分。
// 例：原价 10.00，额度剩 4.00（5 折），平时 7 折：4.00 × 0.5 + 6.00 × 0.7 = 6.20，用掉 4.00，额度到 0。
// 这样额度正好用到 0，不多用也不剩零头，每张单记着从哪笔额度用了多少原价。
//
// 每月阶梯（00267、00268，第二步）接在额度后面：开关开着时每张单记原价（order_reseller_list_amounts），本月累计过了门槛的那部分
// 原价按阶梯折扣算，跨门槛的那一单同样拆开、整单只截一次分。见 MonthlyTier 与 quotaPool.price。

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/aegispanel/aegis/internal/module/order/model"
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

// MonthlyTier 是分销商的每月阶梯（00267、00268）。非 nil 表示开关对他开着：每张单都记原价（本月累计从这时算起）；
// Threshold 为 0 是没配阶梯，只记不打折。本月（站点时区自然月，Start 是本月一号零点）原价累计到 Threshold 之前按平时折扣，
// 超出的部分按 DiscountBP。额度先用；额度用掉的那部分原价也算进本月累计。
// At 是定价那一刻（Start 按它算）：这一批的累计行都记成这一刻，月底零点前后的一批单定价按哪个月、累计就记进哪个月。
type MonthlyTier struct {
	Start      time.Time
	At         time.Time
	Threshold  decimal.Decimal
	DiscountBP int
}

// ResellerMonthAmount 是一位分销商从 since 起的本月原价累计（分销中心与后台显示进度用，只读）。
func (s *Service) ResellerMonthAmount(ctx context.Context, userID uuid.UUID, since time.Time) (decimal.Decimal, error) {
	return s.repo.ResellerMonthAmount(ctx, userID, since)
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

// monthSlot 是池子里的每月阶梯：used 是本月到此刻的原价累计（含这个池里前面几单），bp 为 0 是不打阶梯折扣（没配或不比平时优惠），
// at 是定价那一刻（累计行记成它）。
type monthSlot struct {
	used      decimal.Decimal
	threshold decimal.Decimal
	bp        int
	at        time.Time
}

// alloc 是一单的定价分配：从哪几笔额度用了多少原价；记本月累计时 list 是整单原价，其中 tierList 按 tierBP 算，at 是定价那一刻。
type alloc struct {
	takes    []quotaTake
	list     decimal.Decimal
	tierList decimal.Decimal
	tierBP   int
	at       time.Time
}

// quotaPool 是一次建单（或一批）里可用的额度与每月阶梯；nil 按平时折扣算、什么都不记。
type quotaPool struct {
	slots []quotaSlot
	month *monthSlot
}

// loadQuotaPool 按已用量算每笔额度还剩多少，按本月累计算阶梯还差多少。没有额度也没有阶梯时不读库
// （开关关着时 reseller 两样都不传，返回 nil）。折扣不比平时更优惠的额度与阶梯不用（用了只会多收钱）。
func (s *Service) loadQuotaPool(ctx context.Context, userID uuid.UUID, quotas []DiscountQuota, tier *MonthlyTier, normalBP int) (*quotaPool, error) {
	if len(quotas) == 0 && tier == nil {
		return nil, nil
	}
	normal := clampBP(normalBP)
	p := &quotaPool{}
	if len(quotas) > 0 {
		ids := make([]uuid.UUID, len(quotas))
		for i, q := range quotas {
			ids[i] = q.ID
		}
		used, err := s.DiscountQuotaUsages(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, q := range quotas {
			if clampBP(q.DiscountBP) <= normal {
				continue
			}
			if left := q.Amount.Sub(used[q.ID].Used); left.IsPositive() {
				p.slots = append(p.slots, quotaSlot{id: q.ID, bp: clampBP(q.DiscountBP), left: left})
			}
		}
	}
	if tier != nil {
		used, err := s.repo.ResellerMonthAmount(ctx, userID, tier.Start)
		if err != nil {
			return nil, err
		}
		p.month = &monthSlot{used: used, threshold: tier.Threshold, at: tier.At}
		if tier.Threshold.IsPositive() && clampBP(tier.DiscountBP) > normal {
			p.month.bp = clampBP(tier.DiscountBP)
		}
	}
	return p, nil
}

// clampBP 把折扣收在 0–ResellerDiscountBPMax（同 resellerPrice）。
func clampBP(bp int) int { return min(max(bp, 0), settingssvc.ResellerDiscountBPMax) }

// price 是原价 list 这一份的分销价，并从池里扣掉用到的额度、把原价加进本月累计（报价用的是一次性的池，扣了也不落库）。
// 先吃额度（到期早的先用）；剩下的原价里，本月累计到门槛之前的按平时折扣，超出门槛的按阶梯折扣；整单只截一次分。
// 例：平时 7 折，阶梯门槛 9300、5 折，本月已 9295，原价 10、没有额度：5 × 0.7 + 5 × 0.5 = 6.00，累计到 9305。
// 没用到额度也没用到阶梯时就是 resellerPrice(list, normalBP)，与没有额度、没有阶梯时逐分相同。
func (p *quotaPool) price(list decimal.Decimal, normalBP int) (decimal.Decimal, alloc) {
	if p == nil || !list.IsPositive() {
		return resellerPrice(list, normalBP), alloc{}
	}
	rest := list
	var a alloc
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
		a.takes = append(a.takes, quotaTake{quotaID: sl.id, bp: sl.bp, list: take})
	}
	if m := p.month; m != nil {
		a.list, a.at = list, m.at
		if m.bp > 0 && rest.IsPositive() {
			// 额度用掉的那部分先算进累计，剩下的才看离门槛还差多少
			room := decimal.Max(m.threshold.Sub(m.used.Add(list.Sub(rest))), decimal.Zero)
			if over := rest.Sub(room); over.IsPositive() {
				a.tierList, a.tierBP = over, m.bp
				rest = rest.Sub(over)
				num = num.Add(over.Mul(decimal.NewFromInt(int64(bpScale - m.bp))))
			}
		}
		m.used = m.used.Add(list)
	}
	if len(a.takes) == 0 && !a.tierList.IsPositive() {
		return resellerPrice(list, normalBP), a
	}
	num = num.Add(rest.Mul(decimal.NewFromInt(int64(bpScale - clampBP(normalBP)))))
	return num.Div(decimal.NewFromInt(bpScale)).Truncate(2), a
}

// saveAlloc 把一单的额度用量与本月原价记下（建单同一事务）。
func (s *Service) saveAlloc(ctx context.Context, o model.Order, a alloc) error {
	if len(a.takes) > 0 {
		rows := make([]repo.DiscountQuotaUse, len(a.takes))
		for i, t := range a.takes {
			rows[i] = repo.DiscountQuotaUse{OrderID: o.ID, QuotaID: t.quotaID, DiscountBP: t.bp, ListAmount: t.list, ReturnedAmount: decimal.Zero}
		}
		if err := s.repo.InsertQuotaUses(ctx, rows); err != nil {
			return err
		}
	}
	if !a.list.IsPositive() {
		return nil
	}
	row := repo.ResellerListAmount{OrderID: o.ID, UserID: o.UserID, ListAmount: a.list, TierAmount: a.tierList, ReturnedAmount: decimal.Zero, CreatedAt: a.at}
	if a.tierList.IsPositive() {
		bp := a.tierBP
		row.TierBP = &bp
	}
	return s.repo.InsertResellerListAmount(ctx, row)
}

// allocTotals 是几单合计用了多少原价的额度、多少原价按阶梯算（审计用）。
type allocTotals struct{ quota, tier decimal.Decimal }

func (t *allocTotals) add(a alloc) {
	for _, q := range a.takes {
		t.quota = t.quota.Add(q.list)
	}
	t.tier = t.tier.Add(a.tierList)
}

// into 把非零的合计写进审计数据。
func (t allocTotals) into(data map[string]any) {
	if t.quota.IsPositive() {
		data["quota_list"] = t.quota.StringFixed(2)
	}
	if t.tier.IsPositive() {
		data["tier_list"] = t.tier.StringFixed(2)
	}
}

// returnResellerUses 在销毁一份分销订阅时把本期那几单用的额度与本月累计按实退比例还回去：全额退的全还，按用量折的按 refund ÷ paid 还
// （向零截到分，宁可少还）；没退钱的不还。本期之前的单已经用掉，不还。已还过的行不再改（销毁只有一次，带旧值条件兜底）。
func (s *Service) returnResellerUses(ctx context.Context, subID uuid.UUID, refund, paid decimal.Decimal) error {
	if !refund.IsPositive() || !paid.IsPositive() {
		return nil
	}
	ids, err := s.subs.PeriodOrderIDsBySubscriptions(ctx, []uuid.UUID{subID})
	if err != nil {
		return err
	}
	num, den := money.MustCents(decimal.Min(refund, paid)), money.MustCents(paid)
	uses, err := s.repo.QuotaUsesByOrders(ctx, ids[subID])
	if err != nil {
		return err
	}
	for _, u := range uses {
		back := money.MulRatio(u.ListAmount, num, den)
		if !back.IsPositive() || u.ReturnedAmount.IsPositive() {
			continue
		}
		if _, err := s.repo.ReturnQuotaUse(ctx, u.OrderID, u.QuotaID, back); err != nil {
			return err
		}
	}
	lists, err := s.repo.ResellerListAmountsByOrders(ctx, ids[subID])
	if err != nil {
		return err
	}
	for _, l := range lists {
		back := money.MulRatio(l.ListAmount, num, den)
		if !back.IsPositive() || l.ReturnedAmount.IsPositive() {
			continue
		}
		if _, err := s.repo.ReturnResellerListAmount(ctx, l.OrderID, back); err != nil {
			return err
		}
	}
	return nil
}
