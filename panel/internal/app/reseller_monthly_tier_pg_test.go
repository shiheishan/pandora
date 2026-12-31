package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
)

// 每月阶梯的真实路径（与折扣额度同一个开关 release.reseller.discount_quota）：后台配门槛与折扣，分销中心看到本月进度，
// 开通跨门槛那一单拆开算、只截一次分，销毁按实退比例扣回本月累计，不比平时优惠的阶梯不用，清掉后回到平时折扣。
// 数字故意不对称：零售价 ¥10、平时 8 折（2000）、门槛 ¥25 原价、过了门槛 5 折（5000）。

type tierReply struct {
	Threshold   int64  `json:"threshold"`
	DiscountBP  int    `json:"discount_bp"`
	MonthAmount int64  `json:"month_amount"`
	Remaining   int64  `json:"remaining"`
	ResetsAt    string `json:"resets_at"`
}

// myTier 读分销中心总览里的 monthly_tier（null 回 nil）。
func (e *giftEnv) myTier() *tierReply {
	e.s.t.Helper()
	st, b := e.s.api(e.s.pub, e.resTok, http.MethodGet, "/v1/me/reseller", "")
	if st != http.StatusOK {
		e.s.t.Fatalf("分销中心总览 %d %s", st, b)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(b), &raw); err != nil {
		e.s.t.Fatal(err)
	}
	if _, ok := raw["monthly_tier"]; !ok {
		e.s.t.Fatalf("总览应总带 monthly_tier：%s", b)
	}
	return decode[struct {
		Tier *tierReply `json:"monthly_tier"`
	}](e.s.t, b).Tier
}

// adminTier 读后台额度面板里的 monthly_tier。
func (e *giftEnv) adminTier() *tierReply {
	e.s.t.Helper()
	st, b := e.s.api(e.s.adm, e.admTok, http.MethodGet, "/v1/resellers/"+e.resUID.String()+"/discount-quotas", "")
	if st != http.StatusOK {
		e.s.t.Fatalf("后台额度面板 %d %s", st, b)
	}
	return decode[struct {
		Tier *tierReply `json:"monthly_tier"`
	}](e.s.t, b).Tier
}

func (e *giftEnv) setTier(body string) (int, string) {
	return e.s.api(e.s.adm, e.admTok, http.MethodPut, "/v1/resellers/"+e.resUID.String()+"/monthly-tier", body)
}

func TestResellerMonthlyTierPath(t *testing.T) {
	e := giftSetup(t)
	s := e.s
	rows := func() int64 {
		return s.count(`SELECT count(*) FROM order_reseller_list_amounts WHERE user_id = ?`, e.resUID)
	}
	audits := func() int64 {
		return s.count(`SELECT count(*) FROM audit_events WHERE action = 'reseller.monthly_tier_changed' AND resource_id = ?`, e.resUID)
	}

	// 开关关着：配不了，总览是 null，开通按平时 8 折，累计表没有行
	if st, b := e.setTier(`{"threshold":2500,"discount_bp":5000}`); st != http.StatusServiceUnavailable {
		t.Fatalf("开关关着配阶梯应 503：%d %s", st, b)
	}
	if e.myTier() != nil {
		t.Fatal("开关关着总览不显示阶梯")
	}
	if _, total := e.openN(1); total != 800 || rows() != 0 {
		t.Fatalf("开关关着按 8 折、不写累计：%d，%d 行", total, rows())
	}

	// 开关开着、没配阶梯：照样按 8 折，但开始记本月原价（10.00）
	s.enableSwitch(e.admTok, settingssvc.SwitchReleaseResellerDiscountQuota)
	if _, total := e.openN(1); total != 800 || rows() != 1 {
		t.Fatalf("没配阶梯按 8 折、记一行累计：%d，%d 行", total, rows())
	}
	if e.myTier() != nil {
		t.Fatal("没配阶梯总览不显示")
	}

	for _, bad := range []string{`{"threshold":0,"discount_bp":5000}`, `{"threshold":2500,"discount_bp":9500}`, `{"threshold":100000001,"discount_bp":5000}`} {
		if st, b := e.setTier(bad); st != http.StatusUnprocessableEntity {
			t.Fatalf("%s 应 422：%d %s", bad, st, b)
		}
	}
	if st, b := e.setTier(`{"threshold":2500,"discount_bp":5000}`); st != http.StatusNoContent {
		t.Fatalf("配阶梯 %d %s", st, b)
	}
	if st, _ := e.setTier(`{"threshold":2500,"discount_bp":5000}`); st != http.StatusNoContent || audits() != 1 {
		t.Fatalf("原样再配不再记审计：%d 条", audits())
	}
	tier := e.myTier()
	if tier == nil || tier.Threshold != 2500 || tier.DiscountBP != 5000 || tier.MonthAmount != 1000 || tier.Remaining != 1500 {
		t.Fatalf("总览应显示门槛 2500、本月 1000、还差 1500：%+v", tier)
	}
	if at, err := time.Parse(time.RFC3339, tier.ResetsAt); err != nil || !at.After(time.Now()) || at.After(time.Now().AddDate(0, 0, 32)) {
		t.Fatalf("重置时刻应在一个月以内：%q %v", tier.ResetsAt, err)
	}

	// 开 2 份：第一份累计 10 → 20 在门槛内 8.00；第二份还差 5：5×0.8 + 5×0.5 = 6.50，合计 14.50
	before := e.balance(e.resUID)
	subs, total := e.openN(2)
	if total != 1450 || e.balance(e.resUID) != before-1450 {
		t.Fatalf("跨门槛合计应 1450：%d", total)
	}
	if n := s.count(`SELECT count(*) FROM order_reseller_list_amounts WHERE user_id = ? AND tier_amount = 5.00 AND tier_bp = 5000`, e.resUID); n != 1 {
		t.Fatalf("跨门槛那单应记 5.00 按阶梯算：%d", n)
	}
	// 过了门槛：整单 5 折 5.00
	more, total := e.openN(1)
	if total != 500 {
		t.Fatalf("过了门槛整单 5 折：%d", total)
	}
	if tier := e.myTier(); tier.MonthAmount != 4000 || tier.Remaining != 0 {
		t.Fatalf("本月 4000、还差 0：%+v", tier)
	}

	// 销毁刚开的那份（待激活、原数退 5.00）：本月累计扣回整单原价 10.00
	if refund := e.destroy(more[0]); refund != 500 {
		t.Fatalf("待激活原数退回 500：%d", refund)
	}
	if tier := e.adminTier(); tier == nil || tier.MonthAmount != 3000 {
		t.Fatalf("后台应看到本月 3000：%+v", tier)
	}

	// 续第一份：报价与实续一致，已过门槛 5.00
	body := `{"subscription_ids":["` + subs[0] + `"]}`
	if st, b := s.api(s.pub, e.resTok, http.MethodPost, "/v1/me/reseller/renew/quote", body); st != http.StatusOK || !strings.Contains(b, `"total":500`) {
		t.Fatalf("续费报价应 500：%d %s", st, b)
	}
	if st, b := s.api(s.pub, e.resTok, http.MethodPost, "/v1/me/reseller/renew", body); (st != http.StatusOK && st != http.StatusCreated) || !strings.Contains(b, `"total":500`) {
		t.Fatalf("续费应扣 500：%d %s", st, b)
	}

	// 改成 9 折（比平时 8 折还贵）：定价不用，总览不显示，后台照样看得到配置
	if st, b := e.setTier(`{"threshold":2500,"discount_bp":1000}`); st != http.StatusNoContent {
		t.Fatalf("改阶梯 %d %s", st, b)
	}
	if _, total := e.openN(1); total != 800 || e.myTier() != nil || e.adminTier() == nil {
		t.Fatalf("更贵的阶梯不用：%d", total)
	}

	// 清掉：后台 null，开关关着也能清
	if st, b := s.api(s.adm, e.admTok, http.MethodPost, "/v1/switches/"+settingssvc.SwitchReleaseResellerDiscountQuota, `{"enabled":false,"reason":"测试关回去"}`); st != http.StatusOK {
		t.Fatalf("关开关 %d %s", st, b)
	}
	if e.adminTier() == nil {
		t.Fatal("开关关着后台也要看得到配了的阶梯（好清掉）")
	}
	if st, b := e.setTier(`{"threshold":null}`); st != http.StatusNoContent {
		t.Fatalf("开关关着也能清掉：%d %s", st, b)
	}
	if n := s.count(`SELECT count(*) FROM resellers WHERE user_id = ? AND tier_threshold IS NULL AND tier_discount_bp IS NULL`, e.resUID); n != 1 || audits() != 3 {
		t.Fatalf("应已清掉、审计 3 条：%d %d", n, audits())
	}
	n := rows()
	if _, total := e.openN(1); total != 800 || rows() != n {
		t.Fatalf("开关关着按 8 折、不写累计：%d", total)
	}
	s.assertLedgerBalanced()
}
