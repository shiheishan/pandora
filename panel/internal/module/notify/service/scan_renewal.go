package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
)

// renewal 是到期类通知里「这一份怎么续」：能续就带续费页、价格与最后期限，不能续（一次性套餐、停止续费、已删除）就指去选购。
// 链接按信的种类带来源标记，所以这里只存路径，各路写通知时经 vars 拼出。
type renewal struct {
	Renewable bool
	Vars      map[string]string // 能续：renew_price、renew_deadline；链接变量由 vars 补上
	Target    string            // 站内信点开去的页面（hash 路径）
}

// vars 是这一份的模板变量：能续时 renew_url，不能续时 plans_url，链接带来源标记 from（见 noticeLink）。
func (r renewal) vars(base, from string) map[string]string {
	out := make(map[string]string, len(r.Vars)+1)
	for k, v := range r.Vars {
		out[k] = v
	}
	if r.Renewable {
		out["renew_url"] = noticeLink(base, from, r.Target)
	} else {
		out["plans_url"] = noticeLink(base, from, r.Target)
	}
	return out
}

// noticeLink 是提醒里回站的链接：<主域名>/?from=<标记>#<路径>。标记在 # 前面，用户端落地时（customer/landing.ts）
// 记成来源，按信拆回站、续费的转化；只说明是哪一种信，不带用户、订阅或投递的标识。主域名没配时为空串。
func noticeLink(base, from, path string) string {
	if base == "" {
		return ""
	}
	if from == "" {
		return base + "/#" + path
	}
	return base + "/?from=" + from + "#" + path
}

// 提醒链接的来源标记（小写，不超过 32 字符，格式同 landing.ts 的 CHANNEL_RE）。天数是扫描的档位，不是实际天数。
func expiringFrom(renewable bool, day int) string {
	if !renewable {
		return fmt.Sprintf("n-ending-%dd", day)
	}
	return fmt.Sprintf("n-expiring-%dd", day)
}

func expiredFrom(renewable bool, day int) string {
	switch {
	case !renewable:
		return "n-ended"
	case day == 0:
		return "n-expired"
	default:
		return fmt.Sprintf("n-recall-%dd", day)
	}
}

// renewPriceUnknown 是套餐一个在售价格都没有时的价格写法（续费页会说明为什么续不了）。
const renewPriceUnknown = "以续费页为准"

// renewals 批量算一批到期类候选的续费信息（套餐、价格档各一次批量读），键是订阅 id。
// 能不能续与用户端「我的套餐」的 renewable 同口径（订阅套餐、允许续费、没删）；价格与续费页的默认档同口径
// （customer/screens/common/quote.ts 的 defaultTier：原价格档仍在售 → 同样长的在售档 → 最短的一档）。
//
// 续费保持原价开着时，价格按 catalog 的 PickRenewalPrice（与续费报价同一个取价）写，按原价续的后面带上保留截止时间。
func (s *Service) renewals(ctx context.Context, cands []subsvc.NotifyCandidate, loc *time.Location, now time.Time) (map[uuid.UUID]renewal, error) {
	out := make(map[uuid.UUID]renewal, len(cands))
	if len(cands) == 0 {
		return out, nil
	}
	cfg, err := s.settings.RenewalPrice(ctx)
	if err != nil {
		return nil, err
	}
	keep := renewalKeep{days: cfg.ActiveKeepDays(), loc: loc, now: now}
	planSet, priceSet := map[uuid.UUID]struct{}{}, map[uuid.UUID]struct{}{}
	for _, c := range cands {
		planSet[c.PlanID] = struct{}{}
		if c.PriceID != nil {
			priceSet[*c.PriceID] = struct{}{}
		}
	}
	plans, err := s.plans.PlansByIDs(ctx, setKeys(planSet))
	if err != nil {
		return nil, err
	}
	prices, err := s.plans.PricesByIDs(ctx, setKeys(priceSet))
	if err != nil {
		return nil, err
	}
	active, err := s.plans.ActivePricesByPlans(ctx, setKeys(planSet))
	if err != nil {
		return nil, err
	}
	for _, c := range cands {
		p, ok := plans[c.PlanID]
		if !ok || p.Kind != catalogsvc.KindSubscription || !p.AllowRenewal || p.DeletedAt != nil {
			out[c.SubscriptionID] = renewal{Target: "/plans"}
			continue
		}
		path := "/checkout?renew=" + c.SubscriptionID.String()
		out[c.SubscriptionID] = renewal{
			Renewable: true,
			Vars: map[string]string{
				"renew_price":    renewPriceText(c, prices, active[c.PlanID], keep),
				"renew_deadline": noticeTime(c.PeriodEnd.Add(subsvc.RenewalWindow), loc),
			},
			Target: path,
		}
	}
	return out, nil
}

// renewPriceText 写续费页默认那一档的价格，如「15.00 元（月付）」。tiers 是这个套餐的在售价格，从短到长。
// 续费保持原价开着（keep.days > 0）时按 PickRenewalPrice 取原价那一档，按原价续的写「20.00 元（月付，老用户价，保留到 …）」；
// 取不到时与关着一样往下走。
func renewPriceText(c subsvc.NotifyCandidate, prices map[uuid.UUID]catalogsvc.Price, tiers []catalogsvc.Price, keep renewalKeep) string {
	pick := func(pr catalogsvc.Price) string {
		return pr.UnitAmount.StringFixed(2) + " 元（" + paidCycleLabel(pr.BillingInterval, pr.IntervalCount) + "）"
	}
	if k := catalogsvc.KeepFor(keep.days, c.PriceID, c.PeriodEnd); k != nil {
		if cur, ok := prices[*c.PriceID]; ok {
			if r, ok := catalogsvc.PickRenewalPrice(catalogsvc.RenewalPriceInput{
				PlanID: c.PlanID, Kept: &cur, Active: tiers, Keep: k, Now: keep.now,
			}); ok {
				if r.Kept {
					return r.Price.UnitAmount.StringFixed(2) + " 元（" + paidCycleLabel(r.Price.BillingInterval, r.Price.IntervalCount) +
						"，老用户价，保留到 " + noticeTime(*r.KeepUntil, keep.loc) + "）"
				}
				return pick(r.Price)
			}
		}
	}
	if c.PriceID != nil {
		if cur, ok := prices[*c.PriceID]; ok {
			if cur.Status == catalogsvc.PriceActive && cur.PlanID == c.PlanID {
				return pick(cur)
			}
			for _, t := range tiers {
				if t.BillingInterval == cur.BillingInterval && t.IntervalCount == cur.IntervalCount {
					return pick(t)
				}
			}
		}
	}
	if len(tiers) > 0 {
		return pick(tiers[0])
	}
	return renewPriceUnknown
}

// renewalKeep 是写到期提醒价格时的续费保持原价：生效的保留天数（关着 0）、站点时区与扫描时刻。
type renewalKeep struct {
	days int
	loc  *time.Location
	now  time.Time
}

func setKeys(m map[uuid.UUID]struct{}) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
