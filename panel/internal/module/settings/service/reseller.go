// 分销设置（批 9，2026-11-13）：分销中心的总开关、统一折扣、每个分销商每天最多新开几份、礼品卡前缀、等级表（12-31）。
// reseller 模块在申请、开通、续费时每次现查库，改了下一次操作即生效（低频，不做快照）。
package service

import (
	"context"
	"encoding/json"
	"maps"
	"strconv"
	"strings"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

const (
	keyResellerEnabled    = "reseller.enabled"     // bool，缺省 false：关着时用户端不显示分销中心入口、不收申请，已通过的分销商也不能开、续
	keyResellerDiscountBP = "reseller.discount_bp" // int，缺省 0（不打折），0–ResellerDiscountBPMax，万分比：2000 = 打八折
	keyResellerDailyLimit = "reseller.daily_limit" // int，缺省 200，1–ResellerDailyLimitMax：每个分销商每天（站点时区）最多新开几份
	// string，缺省空：分销礼品卡卡密前面的前缀（只是显示，兑换时不看它，改了旧卡照常能兑），0–8 位大写字母与数字
	keyResellerGiftCardPrefix = "reseller.gift_card_prefix"
	// []ResellerLevel，缺省空（没有等级）：分销等级表，最多 ResellerLevelsMax 档，门槛与折扣都逐档升高（xiaobai 12-31 定）
	keyResellerLevels = "reseller.levels"

	auditResellerChanged = "settings.reseller_updated"

	// ResellerDiscountBPMax 是统一折扣的上限（万分比）：9000 = 最低一折，不让设成白送。
	ResellerDiscountBPMax = 9000
	// ResellerDailyLimitMax 是每日新开上限的可选上界。
	ResellerDailyLimitMax = 2000
	// DefaultResellerDailyLimit 是每日新开上限的缺省值（用户 11-13 定「每天最多开两百份」）。
	DefaultResellerDailyLimit = 200
	// ResellerLevelsMax 是等级表最多几档；ResellerLevelSpendMax 是门槛上限（分，100 万元，与每月阶梯的门槛上限同值）。
	ResellerLevelsMax     = 5
	ResellerLevelSpendMax = 100_000_000
)

var resellerKeys = []string{keyResellerEnabled, keyResellerDiscountBP, keyResellerDailyLimit, keyResellerGiftCardPrefix, keyResellerLevels}

// ResellerSettings 是分销设置。
type ResellerSettings struct {
	Enabled    bool
	DiscountBP int
	DailyLimit int
	// GiftCardPrefix 是分销礼品卡卡密的前缀（已规整成大写，可以为空）
	GiftCardPrefix string
	// Levels 是分销等级表（按门槛升序，读出来永远非 nil；空 = 没有等级）：上个月（站点时区自然月）净花满 Spend，这个月整月按 DiscountBP，
	// 与平时折扣取更优惠的那个（reseller 的 discountOf）
	Levels []ResellerLevel
}

// ResellerLevel 是等级表的一档：Spend 是门槛（分，1–ResellerLevelSpendMax），DiscountBP 是折扣（万分比，1–ResellerDiscountBPMax）。
type ResellerLevel struct {
	Spend      int64 `json:"spend"`
	DiscountBP int   `json:"discount_bp"`
}

// GiftCardPrefixMax 是卡密前缀的最多位数。
const GiftCardPrefixMax = 8

// validGiftCardPrefix 报告前缀是不是 0–GiftCardPrefixMax 位大写字母与数字。
func validGiftCardPrefix(p string) bool {
	if len(p) > GiftCardPrefixMax {
		return false
	}
	for _, r := range p {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// ResellerSettings 读分销设置。库里的值解不开按缺省值并 Warn（开通、续费路径上不能因为它失败）。
func (s *Service) ResellerSettings(ctx context.Context) (ResellerSettings, error) {
	vals, err := s.store.Values(ctx, resellerKeys)
	if err != nil {
		return ResellerSettings{}, err
	}
	return decodeResellerSettings(ctx, vals), nil
}

// ValidateResellerSettings 校验折扣与每日上限的范围。
func ValidateResellerSettings(v ResellerSettings) error {
	fields := map[string]string{}
	if v.DiscountBP < 0 || v.DiscountBP > ResellerDiscountBPMax {
		fields["discount_bp"] = "折扣要在 0 到 " + strconv.Itoa(ResellerDiscountBPMax/100) + "% 之间"
	}
	if v.DailyLimit < 1 || v.DailyLimit > ResellerDailyLimitMax {
		fields["daily_limit"] = "每天上限要在 1 到 " + strconv.Itoa(ResellerDailyLimitMax) + " 份之间"
	}
	if !validGiftCardPrefix(v.GiftCardPrefix) {
		fields["gift_card_prefix"] = "卡密前缀最多 " + strconv.Itoa(GiftCardPrefixMax) + " 位，只能是字母和数字"
	}
	maps.Copy(fields, levelFields(v.Levels))
	if len(fields) > 0 {
		return errs.Invalid(fields)
	}
	return nil
}

// levelFields 校验等级表：最多 ResellerLevelsMax 档；门槛 0.01–1000000 元、逐档更高；折扣 0.01%–90%、逐档更优惠。
// 键是 levels 与 levels.<序号>.spend、levels.<序号>.discount_bp（序号从 0 起，与请求里的数组下标一致）。
func levelFields(levels []ResellerLevel) map[string]string {
	fields := map[string]string{}
	if len(levels) > ResellerLevelsMax {
		fields["levels"] = "最多 " + strconv.Itoa(ResellerLevelsMax) + " 档"
		return fields
	}
	for i, l := range levels {
		at := "levels." + strconv.Itoa(i) + "."
		switch {
		case l.Spend < 1 || l.Spend > ResellerLevelSpendMax:
			fields[at+"spend"] = "门槛要在 0.01 到 1000000 元之间"
		case i > 0 && l.Spend <= levels[i-1].Spend:
			fields[at+"spend"] = "门槛要比上一档高"
		}
		switch {
		case l.DiscountBP < 1 || l.DiscountBP > ResellerDiscountBPMax:
			fields[at+"discount_bp"] = "折扣要在 0.01% 到 " + strconv.Itoa(ResellerDiscountBPMax/100) + "% 之间"
		case i > 0 && l.DiscountBP <= levels[i-1].DiscountBP:
			fields[at+"discount_bp"] = "折扣要比上一档更优惠"
		}
	}
	return fields
}

// SetResellerSettings 在锁住本组各行的事务里整份写入分销设置（Levels 为 nil = 不改，空切片 = 清空）；有改动才写 settings.reseller_updated 审计。
func (s *Service) SetResellerSettings(ctx context.Context, v ResellerSettings) error {
	v.GiftCardPrefix = strings.ToUpper(strings.TrimSpace(v.GiftCardPrefix))
	if err := ValidateResellerSettings(v); err != nil {
		return err
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		vals, err := s.store.LockValues(ctx, resellerKeys)
		if err != nil {
			return err
		}
		old := decodeResellerSettings(ctx, vals)
		// Levels 为 nil 是不改：在锁住本组之后用库里的补，不让并发的整份写拿事务外读到的旧表覆盖刚清掉的表
		if v.Levels == nil {
			v.Levels = old.Levels
		}
		changes, b, a := diff(resellerMap(old), resellerMap(v))
		if len(changes) == 0 {
			return nil
		}
		if err := s.writeChanges(ctx, changes); err != nil {
			return err
		}
		return s.writeAudit(ctx, auditResellerChanged, auditResourceSettings, map[string]any{
			"group":  "reseller",
			"before": b,
			"after":  a,
		})
	})
}

func decodeResellerSettings(ctx context.Context, vals map[string]json.RawMessage) ResellerSettings {
	return ResellerSettings{
		Enabled: decodePurchaseItem(ctx, vals, keyResellerEnabled, false, func(bool) bool { return true }),
		DiscountBP: decodePurchaseItem(ctx, vals, keyResellerDiscountBP, 0, func(n int) bool {
			return n >= 0 && n <= ResellerDiscountBPMax
		}),
		DailyLimit: decodePurchaseItem(ctx, vals, keyResellerDailyLimit, DefaultResellerDailyLimit, func(n int) bool {
			return n >= 1 && n <= ResellerDailyLimitMax
		}),
		GiftCardPrefix: decodePurchaseItem(ctx, vals, keyResellerGiftCardPrefix, "", validGiftCardPrefix),
		// 库里的表不合规（档数、门槛、折扣越界或不升）整张按空表：只会按平时折扣收，不会按错的档多给折扣
		Levels: decodePurchaseItem(ctx, vals, keyResellerLevels, []ResellerLevel{}, func(l []ResellerLevel) bool {
			return l != nil && len(levelFields(l)) == 0
		}),
	}
}

func resellerMap(v ResellerSettings) map[string]any {
	return map[string]any{
		keyResellerEnabled:        v.Enabled,
		keyResellerDiscountBP:     v.DiscountBP,
		keyResellerDailyLimit:     v.DailyLimit,
		keyResellerGiftCardPrefix: v.GiftCardPrefix,
		keyResellerLevels:         v.Levels,
	}
}
