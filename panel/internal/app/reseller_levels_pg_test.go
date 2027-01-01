package app

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// 分销等级的真实路径（settings 的 reseller.levels，xiaobai 12-31 定）：上个月净花满多少，这个月整月按几折，与平时折扣取更优惠的。
// 数字不对称：零售价 ¥10、统一 8 折（2000）、这位分销商专属 6.5 折（3500）；表：花满 ¥50 → 6.2 折（3800）、花满 ¥100 → 6 折（4000）。
// 上个月的单靠把 orders.created_at 挪到上个月造（退款分录不许改，留在本月，正是「月底开、月初销毁」）。

type levelReply struct {
	Tiers []struct {
		Spend      int64 `json:"spend"`
		DiscountBP int   `json:"discount_bp"`
	} `json:"tiers"`
	BaseDiscountBP int    `json:"base_discount_bp"`
	MonthSpent     int64  `json:"month_spent"`
	ResetsAt       string `json:"resets_at"`
}

// myLevel 读分销中心总览的生效折扣与 level（null 回 nil）。
func (e *giftEnv) myLevel(tok string) (int, *levelReply) {
	e.s.t.Helper()
	st, b := e.s.api(e.s.pub, tok, http.MethodGet, "/v1/me/reseller", "")
	if st != http.StatusOK || !strings.Contains(b, `"level":`) {
		e.s.t.Fatalf("分销中心总览应总带 level：%d %s", st, b)
	}
	got := decode[struct {
		DiscountBP int         `json:"discount_bp"`
		Level      *levelReply `json:"level"`
	}](e.s.t, b)
	return got.DiscountBP, got.Level
}

// openAt 开 n 份，核对回的单价（含等级的生效折扣）是 unit，回订阅 id 与实付合计（分）。
func (e *giftEnv) openAt(n int, unit int64) ([]string, int64) {
	e.s.t.Helper()
	st, b := e.s.api(e.s.pub, e.resTok, http.MethodPost, "/v1/me/reseller/open", fmt.Sprintf(`{"plan_id":"%s","price_id":"%s","count":%d}`, e.planID, e.priceID, n))
	got := decode[struct {
		IDs       []string `json:"subscription_ids"`
		UnitPrice int64    `json:"unit_price"`
		Total     int64    `json:"total"`
	}](e.s.t, b)
	if (st != http.StatusOK && st != http.StatusCreated) || got.UnitPrice != unit {
		e.s.t.Fatalf("开通应按单价 %d：%d %s", unit, st, b)
	}
	return got.IDs, got.Total
}

func (e *giftEnv) setLevels(levels string) (int, string) {
	return e.s.api(e.s.adm, e.admTok, http.MethodPost, "/v1/settings/reseller", `{"enabled":true,"discount_bp":2000,"daily_limit":200,"levels":`+levels+`}`)
}

// lastMonth 是站点时区上个月 10 号中午（UTC）。
// destroy 销毁一份分销订阅，返回退回余额的钱（分）。
func (e *giftEnv) destroy(subID string) int64 {
	e.s.t.Helper()
	st, b := e.s.api(e.s.pub, e.resTok, http.MethodPost, "/v1/me/reseller/subscriptions/"+subID+"/destroy", "")
	if st != http.StatusOK {
		e.s.t.Fatalf("销毁 %d %s", st, b)
	}
	return decode[struct {
		Refund int64 `json:"refund"`
	}](e.s.t, b).Refund
}

func (e *giftEnv) lastMonth() time.Time {
	e.s.t.Helper()
	_, b := e.s.api(e.s.adm, e.admTok, http.MethodGet, "/v1/settings/site", "")
	loc, err := time.LoadLocation(decode[struct {
		Timezone string `json:"timezone"`
	}](e.s.t, b).Timezone)
	if err != nil {
		loc = time.UTC
	}
	t := time.Now().In(loc)
	return time.Date(t.Year(), t.Month()-1, 10, 12, 0, 0, 0, loc).UTC()
}

func TestResellerLevelsPath(t *testing.T) {
	e := giftSetup(t)
	s := e.s
	if st, b := s.api(s.adm, e.admTok, http.MethodPatch, "/v1/resellers/"+e.resUID.String(), `{"discount_bp":3500,"confirm_above_unified":true}`); st != http.StatusOK && st != http.StatusNoContent {
		t.Fatalf("专属折扣 %d %s", st, b)
	}

	// 空表：按专属 6.5 折，总览 level 为 null，设置回读 levels 是 []
	if st, b := s.api(s.adm, e.admTok, http.MethodGet, "/v1/settings/reseller", ""); st != http.StatusOK || !strings.Contains(b, `"levels":[]`) {
		t.Fatalf("空表应回 levels: []：%d %s", st, b)
	}
	subs, total := e.openAt(8, 650)
	if total != 8*650 {
		t.Fatalf("空表按 6.5 折：%d", total)
	}
	if bp, lv := e.myLevel(e.resTok); bp != 3500 || lv != nil {
		t.Fatalf("空表 discount_bp 3500、level null：%d %+v", bp, lv)
	}

	// 校验：第二档门槛不升、折扣不更优惠，键带序号
	if st, b := e.setLevels(`[{"spend":5000,"discount_bp":3800},{"spend":5000,"discount_bp":3800}]`); st != http.StatusUnprocessableEntity ||
		!strings.Contains(b, `"levels.1.spend":"门槛要比上一档高"`) || !strings.Contains(b, `"levels.1.discount_bp":"折扣要比上一档更优惠"`) {
		t.Fatalf("不升的表应 422：%d %s", st, b)
	}
	if st, b := e.setLevels(`[{"spend":5000,"discount_bp":3800},{"spend":10000,"discount_bp":4000}]`); st != http.StatusOK || !strings.Contains(b, `"levels":[{"spend":5000,"discount_bp":3800},{"spend":10000,"discount_bp":4000}]`) {
		t.Fatalf("写等级表 %d %s", st, b)
	}
	// 不带 levels 的整份写（现有页面、prod-admin 配方）保留等级表
	if st, b := s.api(s.adm, e.admTok, http.MethodPost, "/v1/settings/reseller", `{"enabled":true,"discount_bp":2000,"daily_limit":200}`); st != http.StatusOK || !strings.Contains(b, `"spend":10000`) {
		t.Fatalf("不带 levels 应保留：%d %s", st, b)
	}

	// 这 ¥52 都是本月花的：本月还是 6.5 折，进度里本月 5200
	bp, lv := e.myLevel(e.resTok)
	if bp != 3500 || lv == nil || len(lv.Tiers) != 2 || lv.BaseDiscountBP != 3500 || lv.MonthSpent != 5200 {
		t.Fatalf("本月花的定下个月：%d %+v", bp, lv)
	}
	if at, err := time.Parse(time.RFC3339, lv.ResetsAt); err != nil || !at.After(time.Now()) || at.After(time.Now().AddDate(0, 0, 32)) {
		t.Fatalf("resets_at 应是下月一号：%q %v", lv.ResetsAt, err)
	}

	// 挪到上个月：上月净花 ¥52 ≥ ¥50 → 本月 6.2 折；本月从 0 记
	s.exec(`UPDATE orders SET created_at = ? WHERE user_id = ? AND channel = 'reseller'`, e.lastMonth(), e.resUID)
	if bp, lv := e.myLevel(e.resTok); bp != 3800 || lv == nil || lv.MonthSpent != 0 {
		t.Fatalf("上月 ¥52 应 6.2 折、本月 0：%d %+v", bp, lv)
	}
	if _, total := e.openAt(1, 620); total != 620 {
		t.Fatalf("开通按 6.2 折：%d", total)
	}
	body := `{"subscription_ids":["` + subs[1] + `"]}`
	if st, b := s.api(s.pub, e.resTok, http.MethodPost, "/v1/me/reseller/renew/quote", body); st != http.StatusOK || !strings.Contains(b, `"total":620`) {
		t.Fatalf("续费报价应 620：%d %s", st, b)
	}
	if st, b := s.api(s.pub, e.resTok, http.MethodPost, "/v1/me/reseller/renew", body); (st != http.StatusOK && st != http.StatusCreated) || !strings.Contains(b, `"total":620`) {
		t.Fatalf("续费应扣 620：%d %s", st, b)
	}

	// 本月销毁那份（上月开 6.50、本月续 6.20，都没用过，原数退 12.70）：先摊到最新的续费单（本月 6.20），余下 6.50 摊回上月那张，
	// 上月变 ¥45.50 < ¥50，之后的单回到 6.5 折；本月 6.20 + 6.20 − 6.20 = 6.20
	if refund := e.destroy(subs[1]); refund != 1270 {
		t.Fatalf("待激活原数退回 1270：%d", refund)
	}
	if bp, lv := e.myLevel(e.resTok); bp != 3500 || lv == nil || lv.MonthSpent != 620 {
		t.Fatalf("退款记回被退的单所在的月份：%d %+v", bp, lv)
	}
	if _, total := e.openAt(1, 650); total != 650 {
		t.Fatalf("退款后当场回到 6.5 折：%d", total)
	}

	// 专属 5.8 折（4200）比表里每一档都优惠：照旧 5.8 折，level 为 null
	other, otherTok := e.reseller(20000)
	if st, b := s.api(s.adm, e.admTok, http.MethodPatch, "/v1/resellers/"+other.String(), `{"discount_bp":4200,"confirm_above_unified":true}`); st != http.StatusOK && st != http.StatusNoContent {
		t.Fatalf("专属折扣 %d %s", st, b)
	}
	if bp, lv := e.myLevel(otherTok); bp != 4200 || lv != nil {
		t.Fatalf("更优惠的专属不看等级：%d %+v", bp, lv)
	}

	// 清空：level 为 null
	if st, b := e.setLevels(`[]`); st != http.StatusOK || !strings.Contains(b, `"levels":[]`) {
		t.Fatalf("清空 %d %s", st, b)
	}
	if bp, lv := e.myLevel(e.resTok); bp != 3500 || lv != nil {
		t.Fatalf("清空后 3500、null：%d %+v", bp, lv)
	}
	s.assertLedgerBalanced()
}
