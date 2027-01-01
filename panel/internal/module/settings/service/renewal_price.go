// 续费保持原价（renewal 组）：开着时，续同一套餐、同一时长的老用户在到期后保留天数内按订阅记着的原价续（原价与现价取低），
// 过了保留期或换时长按现价。读的一方是 order 的续费报价与建单、subscription 的「我的套餐」、notify 的到期提醒，
// 每次现查库，改了下一次报价即生效。关着时续费取价与没有这组设置时逐分一致。
package service

import (
	"context"
	"encoding/json"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

const (
	keyRenewalKeepPrice = "renewal.keep_price" // bool，缺省 false（关）
	keyRenewalKeepDays  = "renewal.keep_days"  // int，缺省 3，1–RenewalKeepDaysMax

	auditRenewalPriceChanged = "settings.renewal_price_updated"

	// DefaultRenewalKeepDays 是到期后原价保留几天的缺省值。
	DefaultRenewalKeepDays = 3
	// RenewalKeepDaysMax 是保留天数上界：与订阅的续费窗口（subscription 的 RenewalWindow，30 天）一样长，过了窗口本来就不能续。
	RenewalKeepDaysMax = 30
)

var renewalPriceKeys = []string{keyRenewalKeepPrice, keyRenewalKeepDays}

// RenewalPrice 是续费保持原价的设置。
type RenewalPrice struct {
	// KeepPrice 为真时续费保持原价
	KeepPrice bool
	// KeepDays 是到期后原价保留几天（到期时刻 + 天数 × 24 小时，含那一刻）
	KeepDays int
}

// ActiveKeepDays 是生效的保留天数：关着时 0（按现价续）。
func (v RenewalPrice) ActiveKeepDays() int {
	if !v.KeepPrice {
		return 0
	}
	return v.KeepDays
}

// RenewalPrice 读续费保持原价。库里的值解不开时 Warn 后取缺省（关、3 天）：读的一方在续费建单路径上，不能因此让续费失败。
func (s *Service) RenewalPrice(ctx context.Context) (RenewalPrice, error) {
	vals, err := s.store.Values(ctx, renewalPriceKeys)
	if err != nil {
		return RenewalPrice{}, err
	}
	return decodeRenewalPrice(ctx, vals), nil
}

// ValidateRenewalPrice 校验保留天数在 1–RenewalKeepDaysMax。
func ValidateRenewalPrice(v RenewalPrice) error {
	if v.KeepDays < 1 || v.KeepDays > RenewalKeepDaysMax {
		return errs.Invalid(map[string]string{"keep_days": "保留天数要在 1 到 30 之间"})
	}
	return nil
}

// SetRenewalPrice 在锁住本组各行的事务里整份写入；有改动才写 settings.renewal_price_updated 审计。
func (s *Service) SetRenewalPrice(ctx context.Context, v RenewalPrice) error {
	if err := ValidateRenewalPrice(v); err != nil {
		return err
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		// 两个键都还没有时 LockValues 锁不到行：并发两次保存会各写一半，拼出谁都没提交过的组合（开 + 30 天）。
		// 先按固定顺序补上缺省值（已有就不动），再锁、再比，后到的一方等前一方提交后按它的结果比较
		if err := s.seedRenewalPrice(ctx); err != nil {
			return err
		}
		vals, err := s.store.LockValues(ctx, renewalPriceKeys)
		if err != nil {
			return err
		}
		old := decodeRenewalPrice(ctx, vals)
		changes, b, a := diff(renewalPriceMap(old), renewalPriceMap(v))
		if len(changes) == 0 {
			return nil
		}
		if err := s.writeChanges(ctx, changes); err != nil {
			return err
		}
		return s.writeAudit(ctx, auditRenewalPriceChanged, auditResourceSettings, map[string]any{
			"group":  "renewal",
			"before": b,
			"after":  a,
		})
	})
}

// seedRenewalPrice 按 renewalPriceKeys 的顺序把缺省值写进还没有的键。
func (s *Service) seedRenewalPrice(ctx context.Context) error {
	defaults := renewalPriceMap(RenewalPrice{KeepDays: DefaultRenewalKeepDays})
	for _, k := range renewalPriceKeys {
		raw, err := json.Marshal(defaults[k])
		if err != nil {
			return err
		}
		if _, err := s.store.InsertIfAbsent(ctx, k, raw); err != nil {
			return err
		}
	}
	return nil
}

func decodeRenewalPrice(ctx context.Context, vals map[string]json.RawMessage) RenewalPrice {
	return RenewalPrice{
		KeepPrice: decodePurchaseItem(ctx, vals, keyRenewalKeepPrice, false, func(bool) bool { return true }),
		KeepDays: decodePurchaseItem(ctx, vals, keyRenewalKeepDays, DefaultRenewalKeepDays, func(n int) bool {
			return n >= 1 && n <= RenewalKeepDaysMax
		}),
	}
}

func renewalPriceMap(v RenewalPrice) map[string]any {
	return map[string]any{
		keyRenewalKeepPrice: v.KeepPrice,
		keyRenewalKeepDays:  v.KeepDays,
	}
}
