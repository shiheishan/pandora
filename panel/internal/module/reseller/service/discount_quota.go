package service

// 折扣额度（00265，发布开关 release.reseller.discount_quota）：管理员给某个分销商发一笔「按某个折扣买多少原价」，写明到期时刻。
// 分销商开、续、礼品卡兑换、分站拿货价都先吃额度（order 的 discount_quota.go 按额度分配定价、记用量），用完或过期回到平时的折扣。
// 这里管发、停、列出用量，并在定价前把生效中的额度交给 order。开关对这位分销商关着时不读不写额度表，后台也发不了。

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	idemsvc "github.com/aegispanel/aegis/internal/module/idempotency/service"
	ordersvc "github.com/aegispanel/aegis/internal/module/order/service"
	"github.com/aegispanel/aegis/internal/module/reseller/model"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/money"
)

// 审计动作（资源是分销商账号）。
const (
	ActionDiscountQuotaGranted = "reseller.discount_quota_granted"
	ActionDiscountQuotaRevoked = "reseller.discount_quota_revoked"
)

// 一笔额度的上下限（与 00265 的 CHECK 同值）。
var (
	discountQuotaAmountMax = decimal.NewFromInt(100000)
	// discountQuotaMaxSpan 是到期时刻最远能定到多久以后
	discountQuotaMaxSpan = 366 * 24 * time.Hour
)

var (
	errQuotaNotReleased = errs.Newf(errs.Unavailable, "折扣额度暂未对这位分销商开放")
	errQuotaEnded       = errs.Newf(errs.Conflict, "这笔额度已经停用或过期了")
)

// 一笔额度的状态（给页面看，不进库）。
const (
	QuotaActive  = "active"
	QuotaUsedUp  = "used_up"
	QuotaExpired = "expired"
	QuotaRevoked = "revoked"
)

// QuotaView 是一笔额度连同用量：Used、Remaining 是原价（元），Orders 是用到它的单数。
type QuotaView struct {
	ID         uuid.UUID
	DiscountBP int
	Amount     decimal.Decimal
	Used       decimal.Decimal
	Remaining  decimal.Decimal
	Orders     int
	ExpiresAt  time.Time
	State      string
	Note       string
	CreatedAt  time.Time
	RevokedAt  *time.Time
}

// quotaReleased 读折扣额度的发布开关对这位分销商开没开。读出错返回错误（不当成关着：关着会按平时折扣多收钱）。
func (s *Service) quotaReleased(ctx context.Context, userID uuid.UUID) (bool, error) {
	return s.settings.SwitchEnabledFor(ctx, settingssvc.SwitchReleaseResellerDiscountQuota, userID)
}

// pricingTerms 是交给 order 定价的额度与每月阶梯：开关对他开着时，额度是生效中的（没停用、没过期）按到期先后排，阶梯带本月月初
// （没配阶梯也给，只记本月原价）；关着时两样都为空，不读额度表、不写累计。m 是调用方读到的分销商行。
// 调用方开、续、兑换、分站下单时已锁住分销商行，同一个分销商的扣额度、累计串行；报价不锁。
func (s *Service) pricingTerms(ctx context.Context, m model.Reseller) ([]ordersvc.DiscountQuota, *ordersvc.MonthlyTier, error) {
	on, err := s.quotaReleased(ctx, m.UserID)
	if err != nil || !on {
		return nil, nil, err
	}
	now := s.clock()
	rows, err := s.repo.ActiveDiscountQuotas(ctx, m.UserID, now)
	if err != nil {
		return nil, nil, err
	}
	out := make([]ordersvc.DiscountQuota, len(rows))
	for i, q := range rows {
		out[i] = ordersvc.DiscountQuota{ID: q.ID, DiscountBP: q.DiscountBP, Amount: q.Amount}
	}
	_, start, _, err := s.monthBounds(ctx, now)
	if err != nil {
		return nil, nil, err
	}
	tier := &ordersvc.MonthlyTier{Start: start, At: now, Threshold: decimal.Zero}
	if m.TierThreshold != nil && m.TierDiscountBP != nil {
		tier.Threshold, tier.DiscountBP = *m.TierThreshold, *m.TierDiscountBP
	}
	return out, tier, nil
}

// quotaViews 给几笔额度拼上用量与状态（一条查用量的语句）。
func (s *Service) quotaViews(ctx context.Context, rows []model.DiscountQuota) ([]QuotaView, error) {
	if len(rows) == 0 {
		return []QuotaView{}, nil
	}
	ids := make([]uuid.UUID, len(rows))
	for i, q := range rows {
		ids[i] = q.ID
	}
	usage, err := s.orders.DiscountQuotaUsages(ctx, ids)
	if err != nil {
		return nil, err
	}
	now := s.clock()
	out := make([]QuotaView, len(rows))
	for i, q := range rows {
		u := usage[q.ID]
		used := u.Used
		if used.IsZero() {
			used = decimal.Zero
		}
		v := QuotaView{
			ID: q.ID, DiscountBP: q.DiscountBP, Amount: q.Amount, Used: used, Remaining: decimal.Max(q.Amount.Sub(used), decimal.Zero),
			Orders: u.Orders, ExpiresAt: q.ExpiresAt, Note: q.Note, CreatedAt: q.CreatedAt, RevokedAt: q.RevokedAt,
		}
		switch {
		case q.RevokedAt != nil:
			v.State = QuotaRevoked
		case !q.ExpiresAt.After(now):
			v.State = QuotaExpired
		case !v.Remaining.IsPositive():
			v.State = QuotaUsedUp
		default:
			v.State = QuotaActive
		}
		out[i] = v
	}
	return out, nil
}

// myQuotas 是分销中心总览要显示的额度：开关开着时，生效中、还有剩余、比平时折扣 normalBP 更优惠的（更差的定价时不用），按先用哪笔排。
// 读开关出错时不显示（只是展示：真正开、续时读错照样报错，不会按错的价扣钱），不让整个分销中心打不开。
func (s *Service) myQuotas(ctx context.Context, userID uuid.UUID, normalBP int) ([]QuotaView, error) {
	if on, err := s.quotaReleased(ctx, userID); err != nil || !on {
		return nil, nil
	}
	rows, err := s.repo.ActiveDiscountQuotas(ctx, userID, s.clock())
	if err != nil {
		return nil, err
	}
	all, err := s.quotaViews(ctx, rows)
	if err != nil {
		return nil, err
	}
	out := make([]QuotaView, 0, len(all))
	for _, v := range all {
		if v.State == QuotaActive && v.DiscountBP > normalBP {
			out = append(out, v)
		}
	}
	return out, nil
}

// AdminQuotas 是后台分销商详情里的折扣额度：Released 是开关对他开着（关着时页面不给发）；Tier 是配了的每月阶梯与本月进度（没配为 nil）。
type AdminQuotas struct {
	Released bool
	Items    []QuotaView
	Tier     *TierView
}

// AdminDiscountQuotas 列一位分销商的额度与用量（新的在前，最多 50 笔）与配了的每月阶梯。开关关着时不读额度表。
func (s *Service) AdminDiscountQuotas(ctx context.Context, resellerID uuid.UUID) (AdminQuotas, error) {
	if _, err := adminPrincipal(ctx); err != nil {
		return AdminQuotas{}, err
	}
	m, ok, err := s.repo.Reseller(ctx, resellerID, false)
	if err != nil {
		return AdminQuotas{}, err
	} else if !ok {
		return AdminQuotas{}, errs.New(errs.NotFound)
	}
	on, err := s.quotaReleased(ctx, resellerID)
	if err != nil {
		return AdminQuotas{}, err
	}
	out := AdminQuotas{Released: on, Items: []QuotaView{}}
	// 配了的阶梯开关关着也给看（后台能清掉；本月累计停在关之前）
	if out.Tier, err = s.tierView(ctx, m); err != nil {
		return AdminQuotas{}, err
	}
	if !on {
		return out, nil
	}
	rows, err := s.repo.DiscountQuotas(ctx, resellerID)
	if err != nil {
		return AdminQuotas{}, err
	}
	if out.Items, err = s.quotaViews(ctx, rows); err != nil {
		return AdminQuotas{}, err
	}
	return out, nil
}

// QuotaGrant 是后台发一笔额度：DiscountBP 是额度里的折扣（万分比，1–ResellerDiscountBPMax），Amount 是能按它买的原价合计（元），
// ExpiresAt 是到期时刻（晚于现在、最远一年后），Note 是给自己看的备注（≤200 字）。
type QuotaGrant struct {
	DiscountBP int
	Amount     decimal.Decimal
	ExpiresAt  time.Time
	Note       string
}

// GrantDiscountQuota 给一位分销商发一笔折扣额度（暂停中的也能发，恢复后能用），立即生效。
// reply 是幂等重放用的响应（handler 给，与首发同一个转换），与插入同一事务录下：丢了响应再提交只拿回同一笔，不会发两笔。
func (s *Service) GrantDiscountQuota(ctx context.Context, resellerID uuid.UUID, in QuotaGrant, reply func(uuid.UUID) (idemsvc.Response, error)) (uuid.UUID, error) {
	p, err := adminPrincipal(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	now := s.clock()
	bad := map[string]string{}
	if in.DiscountBP < 1 || in.DiscountBP > settingssvc.ResellerDiscountBPMax {
		bad["discount_bp"] = "折扣要在 0.01% 到 " + bpPercent(settingssvc.ResellerDiscountBPMax) + "% 之间"
	}
	if money.Check(in.Amount) != nil || !in.Amount.IsPositive() || in.Amount.GreaterThan(discountQuotaAmountMax) {
		bad["amount"] = "额度要在 0.01 到 100000 元之间"
	}
	if !in.ExpiresAt.After(now) || in.ExpiresAt.Sub(now) > discountQuotaMaxSpan {
		bad["expires_at"] = "到期时间要晚于现在，最远一年以后"
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > noteMax || hasControl(note, '\n') {
		bad["note"] = "备注最多 200 个字"
	}
	if len(bad) > 0 {
		return uuid.Nil, errs.Invalid(bad)
	}
	q := model.DiscountQuota{
		ID: uuid.Must(uuid.NewV7()), ResellerID: resellerID, DiscountBP: in.DiscountBP, Amount: in.Amount,
		ExpiresAt: in.ExpiresAt.UTC().Truncate(time.Microsecond), Note: note, CreatedBy: p.UserID, CreatedAt: now,
	}
	err = s.withReply(ctx, func(ctx context.Context) error {
		// 锁分销商行：与他正在进行的开、续、兑换、分站下单串行，发完下一单就按新额度算
		if _, ok, err := s.repo.Reseller(ctx, resellerID, true); err != nil {
			return err
		} else if !ok {
			return errs.New(errs.NotFound)
		}
		if on, err := s.quotaReleased(ctx, resellerID); err != nil {
			return err
		} else if !on {
			return errQuotaNotReleased
		}
		if err := s.repo.InsertDiscountQuota(ctx, &q); err != nil {
			return err
		}
		return s.writeAudit(ctx, ActionDiscountQuotaGranted, resourceUser, resellerID, map[string]any{
			"quota_id": q.ID.String(), "discount_bp": q.DiscountBP, "amount": q.Amount.StringFixed(2),
			"expires_at": q.ExpiresAt.Format(time.RFC3339), "note": q.Note,
		})
	}, replyOf(reply, &q.ID))
	if err != nil {
		return uuid.Nil, err
	}
	return q.ID, nil
}

// RevokeDiscountQuota 提前停用一笔还在生效的额度：之后的单不再用它，已用的不动（已付的单不改价）。
// 已停用或已过期的回 409；开关关着时也能停（只是收紧）。
func (s *Service) RevokeDiscountQuota(ctx context.Context, resellerID, quotaID uuid.UUID) error {
	p, err := adminPrincipal(ctx)
	if err != nil {
		return err
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		if _, ok, err := s.repo.Reseller(ctx, resellerID, true); err != nil {
			return err
		} else if !ok {
			return errs.New(errs.NotFound)
		}
		q, ok, err := s.repo.DiscountQuota(ctx, resellerID, quotaID)
		if err != nil {
			return err
		}
		if !ok {
			return errs.New(errs.NotFound)
		}
		now := s.clock()
		done, err := s.repo.RevokeDiscountQuota(ctx, resellerID, quotaID, p.UserID, now)
		if err != nil {
			return err
		}
		if !done {
			return errQuotaEnded
		}
		return s.writeAudit(ctx, ActionDiscountQuotaRevoked, resourceUser, resellerID, map[string]any{
			"quota_id": q.ID.String(), "discount_bp": q.DiscountBP, "amount": q.Amount.StringFixed(2),
		})
	})
}
