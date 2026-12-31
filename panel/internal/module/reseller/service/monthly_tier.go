package service

// 每月阶梯（00268，折扣额度第二步，与折扣额度同一个发布开关 release.reseller.discount_quota）：后台给某个分销商配
// 「本月原价累计过多少元之后按几折」。本月按站点时区的自然月；累计由 order 记（order_reseller_list_amounts，00267），
// 定价在 order 的 quotaPool.price（额度先用，额度用掉的原价也算进累计，跨门槛那一单拆开算、整单只截一次分）。
// 这里管配置、月初月末，和分销中心、后台要显示的进度。

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/aegispanel/aegis/internal/module/reseller/model"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/money"
)

// ActionMonthlyTierChanged 是后台改了一位分销商的每月阶梯（资源是分销商账号）。
const ActionMonthlyTierChanged = "reseller.monthly_tier_changed"

// monthlyTierThresholdMax 是门槛上限（元，与 00268 的 CHECK 同值）。
var monthlyTierThresholdMax = decimal.NewFromInt(1000000)

// TierView 是一位分销商本月的阶梯进度：MonthAmount 是本月原价累计（减去销毁扣回的），Remaining 是离门槛还差多少（过了为 0），
// ResetsAt 是下个月一号零点（站点时区）。
type TierView struct {
	Threshold   decimal.Decimal
	DiscountBP  int
	MonthAmount decimal.Decimal
	Remaining   decimal.Decimal
	ResetsAt    time.Time
}

// monthBounds 是站点时区上月一号零点、本月一号零点与下月一号零点；时区无效时按 UTC（同 dayStart）。
func (s *Service) monthBounds(ctx context.Context, now time.Time) (prev, start, next time.Time, err error) {
	loc, err := s.siteLocation(ctx)
	if err != nil {
		return time.Time{}, time.Time{}, time.Time{}, err
	}
	t := now.In(loc)
	cur := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
	return cur.AddDate(0, -1, 0).UTC(), cur.UTC(), cur.AddDate(0, 1, 0).UTC(), nil
}

// tierView 读这位分销商本月的进度；没配阶梯回 nil。不看开关（调用方看）。
func (s *Service) tierView(ctx context.Context, m model.Reseller) (*TierView, error) {
	if m.TierThreshold == nil || m.TierDiscountBP == nil {
		return nil, nil
	}
	_, start, next, err := s.monthBounds(ctx, s.clock())
	if err != nil {
		return nil, err
	}
	sum, err := s.orders.ResellerMonthAmount(ctx, m.UserID, start)
	if err != nil {
		return nil, err
	}
	return &TierView{
		Threshold: *m.TierThreshold, DiscountBP: *m.TierDiscountBP, MonthAmount: sum,
		Remaining: decimal.Max(m.TierThreshold.Sub(sum), decimal.Zero), ResetsAt: next,
	}, nil
}

// myTier 是分销中心总览要显示的阶梯：开关开着、配了阶梯、阶梯比平时折扣 normalBP 更优惠时才有（更差的定价时不用）。
// 读出错时不显示（只是展示：真正开、续时读错照样报错，不会按错的价扣钱），不让整个分销中心打不开。
func (s *Service) myTier(ctx context.Context, m model.Reseller, normalBP int) *TierView {
	if m.TierDiscountBP == nil || *m.TierDiscountBP <= normalBP {
		return nil
	}
	if on, err := s.quotaReleased(ctx, m.UserID); err != nil || !on {
		return nil
	}
	v, err := s.tierView(ctx, m)
	if err != nil {
		return nil
	}
	return v
}

// TierSetting 是后台配的每月阶梯：Threshold 是本月原价累计到多少元之后（0.01–1000000），DiscountBP 是之后的折扣（1–ResellerDiscountBPMax）。
type TierSetting struct {
	Threshold  decimal.Decimal
	DiscountBP int
}

// SetMonthlyTier 配或清掉一位分销商的每月阶梯（in 为 nil 是清掉），立即生效：下一单起按新配置算，本月已有的累计照算。
// 配要开关对他开着（否则 503）；清掉开关关着也能做（只是收紧）。没变化不写审计。
func (s *Service) SetMonthlyTier(ctx context.Context, resellerID uuid.UUID, in *TierSetting) error {
	if _, err := adminPrincipal(ctx); err != nil {
		return err
	}
	if in != nil {
		bad := map[string]string{}
		if money.Check(in.Threshold) != nil || !in.Threshold.IsPositive() || in.Threshold.GreaterThan(monthlyTierThresholdMax) {
			bad["threshold"] = "门槛要在 0.01 到 1000000 元之间"
		}
		if in.DiscountBP < 1 || in.DiscountBP > settingssvc.ResellerDiscountBPMax {
			bad["discount_bp"] = "折扣要在 0.01% 到 " + bpPercent(settingssvc.ResellerDiscountBPMax) + "% 之间"
		}
		if len(bad) > 0 {
			return errs.Invalid(bad)
		}
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		// 锁分销商行：与他正在进行的开、续、兑换、分站下单串行
		m, ok, err := s.repo.Reseller(ctx, resellerID, true)
		if err != nil {
			return err
		}
		if !ok {
			return errs.New(errs.NotFound)
		}
		if in != nil {
			if on, err := s.quotaReleased(ctx, resellerID); err != nil {
				return err
			} else if !on {
				return errQuotaNotReleased
			}
		}
		before, after := tierAudit(m.TierThreshold, m.TierDiscountBP), map[string]any(nil)
		cols := map[string]any{"tier_threshold": nil, "tier_discount_bp": nil}
		if in != nil {
			th, bp := in.Threshold, in.DiscountBP
			after = tierAudit(&th, &bp)
			cols["tier_threshold"], cols["tier_discount_bp"] = th, bp
		}
		if sameTier(before, after) {
			return nil
		}
		if err := s.repo.UpdateReseller(ctx, resellerID, cols, s.clock()); err != nil {
			return err
		}
		return s.writeAudit(ctx, ActionMonthlyTierChanged, resourceUser, resellerID, map[string]any{"before": before, "after": after})
	})
}

// tierAudit 是审计里的一档阶梯（nil = 没配）。
func tierAudit(threshold *decimal.Decimal, bp *int) map[string]any {
	if threshold == nil || bp == nil {
		return nil
	}
	return map[string]any{"threshold": threshold.StringFixed(2), "discount_bp": *bp}
}

func sameTier(a, b map[string]any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a["threshold"] == b["threshold"] && a["discount_bp"] == b["discount_bp"]
}
