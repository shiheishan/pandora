package service

import (
	"time"

	"github.com/google/uuid"
)

// 续费保持原价：老用户续同一套餐、同一时长，到期后保留期内按订阅记着的原价（price_id 指向的那条，归档了也算）续，
// 与现价取低；过了保留期、换了时长、没有原价按现价。报价、建单、后台预览、分销续费、「我的套餐」与到期提醒
// 都经 PickRenewalPrice 取价，口径只有这一处。开关（settings 的 renewal 组）关着时调用方不给 RenewalKeep，
// Offer 与 PlanOffers 照原来的规则走（归档价一律不能续），与没有这项功能时逐分一致。

// RenewalKeep 是一份订阅的保留价：原价的 id 与保留截止时间（含这一刻）。由 KeepFor 算，只能从本人的这份订阅读出，
// 不收请求里的值：请求传来的归档价 id 只有等于这里的 PriceID 才能续。
type RenewalKeep struct {
	PriceID uuid.UUID
	Until   time.Time
}

// KeepFor 算一份订阅的保留价：保留截止 = 到期时间 + days × 24 小时。days ≤ 0（开关关着）或订阅没有价格记录时为 nil。
// 截止时间跟着到期时间走：后台延期后自然顺延，不存库。
func KeepFor(days int, priceID *uuid.UUID, periodEnd time.Time) *RenewalKeep {
	if days <= 0 || priceID == nil || *priceID == uuid.Nil {
		return nil
	}
	return &RenewalKeep{PriceID: *priceID, Until: periodEnd.Add(time.Duration(days) * 24 * time.Hour)}
}

// RenewalPriceInput 是续费取价的输入。
type RenewalPriceInput struct {
	// PlanID 是订阅的套餐；不属于它的价格一律不用
	PlanID uuid.UUID
	// Kept 是订阅 price_id 指向的价格（含归档）；nil 是没有价格记录（迁入、赠送）
	Kept *Price
	// Active 是这个套餐的在售价格
	Active []Price
	// Want 是用户选的价格档；nil 续原价那一档
	Want *Price
	// Keep 是这份订阅的保留价（KeepFor）；nil 是开关关着或没有原价
	Keep *RenewalKeep
	// Now 是建单或报价的时刻：晚于 Keep.Until 就不再保留
	Now time.Time
}

// RenewalPick 是续费取到的价。
type RenewalPick struct {
	Price Price
	// Kept 为真是按保留的原价续（原价比现价低，或这个时长停售了）
	Kept bool
	// KeepUntil 是保留截止时间：Kept 为真时给；Lapsed 为真时也给（说明哪一刻过的期）
	KeepUntil *time.Time
	// Current 是同一时长的现价：Kept 为真且有现价时给（前端划线显示）
	Current *Price
	// Lapsed 为真：原价比现价低，但已过保留期，按现价续
	Lapsed bool
}

// sameTier 判断两条价格是不是同一个时长（周期、周期数、一次性的有效天数）。
func sameTier(a, b Price) bool {
	return a.BillingInterval == b.BillingInterval && a.IntervalCount == b.IntervalCount && samePtr(a.ValidityDays, b.ValidityDays)
}

// PickRenewalPrice 按续费保持原价的规则取价；ok 为假是没有能用的价（调用方回 ErrRenewPriceGone）。
//
//	选的价格归档了、又不是这份的原价        → 没有（不能拿别人的或旧的价格 id 按旧价下单）
//	选的时长与原价不同、没有原价、开关关着   → 这个时长的现价（选的价在售就是它自己）
//	晚于保留截止                          → 现价
//	这个时长没有现价（停售）                → 原价
//	否则                                  → 原价与现价取低，相等取现价
func PickRenewalPrice(in RenewalPriceInput) (RenewalPick, bool) {
	kept := in.Kept
	if kept != nil && kept.PlanID != in.PlanID {
		kept = nil
	}
	want := in.Want
	if want == nil {
		want = kept
	}
	if want == nil || want.PlanID != in.PlanID {
		return RenewalPick{}, false
	}
	isKept := kept != nil && want.ID == kept.ID
	if want.Status != PriceActive && !isKept {
		return RenewalPick{}, false
	}
	var current *Price
	if want.Status == PriceActive {
		w := *want
		current = &w
	} else {
		for i := range in.Active {
			if in.Active[i].PlanID == in.PlanID && in.Active[i].Status == PriceActive && sameTier(in.Active[i], *want) {
				c := in.Active[i]
				current = &c
				break
			}
		}
	}
	keepOK := in.Keep != nil && kept != nil && in.Keep.PriceID == kept.ID && sameTier(*kept, *want)
	if !keepOK {
		if current == nil {
			return RenewalPick{}, false
		}
		return RenewalPick{Price: *current}, true
	}
	until := in.Keep.Until
	if in.Now.After(until) {
		if current == nil {
			return RenewalPick{}, false
		}
		return RenewalPick{Price: *current, Lapsed: kept.UnitAmount.LessThan(current.UnitAmount), KeepUntil: lapsedUntil(kept, current, until)}, true
	}
	if current == nil {
		return RenewalPick{Price: *kept, Kept: true, KeepUntil: &until}, true
	}
	if kept.UnitAmount.LessThan(current.UnitAmount) {
		return RenewalPick{Price: *kept, Kept: true, KeepUntil: &until, Current: current}, true
	}
	return RenewalPick{Price: *current}, true
}

// lapsedUntil 只在原价比现价低（真的因为过期多收）时给出过期的那一刻。
func lapsedUntil(kept, current *Price, until time.Time) *time.Time {
	if !kept.UnitAmount.LessThan(current.UnitAmount) {
		return nil
	}
	return &until
}
