package app

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
)

// 折扣额度的真实路径（开关 release.reseller.discount_quota）：后台发额度，分销中心开、续（含报价）、礼品卡兑换先吃额度，
// 跨边界那一单拆开算、只截一次分，销毁按实退比例把额度还回去，开关关上回到平时折扣、不写用量。
// 数字故意不对称：零售价 ¥10、平时 8 折（2000）、额度 5 折（5000）共 ¥25 原价。

type quotaReply struct {
	ID         string `json:"id"`
	DiscountBP int    `json:"discount_bp"`
	Amount     int64  `json:"amount"`
	Used       int64  `json:"used"`
	Remaining  int64  `json:"remaining"`
	Orders     int    `json:"orders"`
	State      string `json:"state"`
}

func (e *giftEnv) quotas() (bool, map[string]quotaReply) {
	e.s.t.Helper()
	st, b := e.s.api(e.s.adm, e.admTok, http.MethodGet, "/v1/resellers/"+e.resUID.String()+"/discount-quotas", "")
	if st != http.StatusOK {
		e.s.t.Fatalf("后台额度列表 %d %s", st, b)
	}
	got := decode[struct {
		Released bool         `json:"released"`
		Items    []quotaReply `json:"items"`
	}](e.s.t, b)
	out := map[string]quotaReply{}
	for _, q := range got.Items {
		out[q.ID] = q
	}
	return got.Released, out
}

func (e *giftEnv) grantQuota(bp int, cents int64) (int, string) {
	return e.grantQuotaBody(quotaBody(bp, cents), uuid.NewString())
}

// quotaBody 是发额度的请求体：7 天后到期，备注只给后台看。
func quotaBody(bp int, cents int64) string {
	exp := time.Now().Add(7 * 24 * time.Hour).UTC().Format(time.RFC3339)
	return fmt.Sprintf(`{"discount_bp":%d,"amount":%d,"expires_at":%q,"note":"仅后台可见"}`, bp, cents, exp)
}

// grantQuotaBody 用给定的幂等键发一笔额度。
func (e *giftEnv) grantQuotaBody(body, key string) (int, string) {
	return e.s.do(e.s.adm, http.MethodPost, "/v1/resellers/"+e.resUID.String()+"/discount-quotas", body,
		map[string]string{"Authorization": "Bearer " + e.admTok, "Idempotency-Key": key})
}

// openN 开 n 份，回订阅 id 与实付合计（分）。
func (e *giftEnv) openN(n int) ([]string, int64) {
	e.s.t.Helper()
	st, b := e.s.api(e.s.pub, e.resTok, http.MethodPost, "/v1/me/reseller/open", fmt.Sprintf(`{"plan_id":"%s","price_id":"%s","count":%d}`, e.planID, e.priceID, n))
	if st != http.StatusOK && st != http.StatusCreated {
		e.s.t.Fatalf("开通 %d %s", st, b)
	}
	got := decode[struct {
		IDs       []string `json:"subscription_ids"`
		UnitPrice int64    `json:"unit_price"`
		Total     int64    `json:"total"`
	}](e.s.t, b)
	if got.UnitPrice != 800 {
		e.s.t.Fatalf("回的单价是平时折扣的 800：%s", b)
	}
	return got.IDs, got.Total
}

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

func TestResellerDiscountQuotaPath(t *testing.T) {
	e := giftSetup(t)
	s := e.s
	uses := func() int64 {
		return s.count(`SELECT count(*) FROM order_discount_quota_uses u JOIN reseller_discount_quotas q ON q.id = u.quota_id WHERE q.reseller_id = ?`, e.resUID)
	}

	// 开关关着：后台不给发、列表说没开放，开通按平时 8 折，两张新表都没有行
	if st, b := e.grantQuota(5000, 2500); st != http.StatusServiceUnavailable {
		t.Fatalf("开关关着发额度应 503：%d %s", st, b)
	}
	if released, items := e.quotas(); released || len(items) != 0 {
		t.Fatalf("开关关着列表应为空、未开放：%v %v", released, items)
	}
	if _, total := e.openN(1); total != 800 {
		t.Fatalf("开关关着按平时 8 折：%d", total)
	}
	if n := s.count(`SELECT count(*) FROM reseller_discount_quotas WHERE reseller_id = ?`, e.resUID) + uses(); n != 0 {
		t.Fatalf("开关关着不写新表：%d 行", n)
	}

	s.enableSwitch(e.admTok, settingssvc.SwitchReleaseResellerDiscountQuota)
	if st, b := e.grantQuota(5000, 0); st != http.StatusUnprocessableEntity || !strings.Contains(b, "amount") {
		t.Fatalf("额度 0 应 422：%d %s", st, b)
	}
	// 丢了响应、同一个键再提交：拿回同一笔，不发第二笔
	body, key := quotaBody(5000, 2500), uuid.NewString()
	st, b := e.grantQuotaBody(body, key)
	if st != http.StatusCreated {
		t.Fatalf("发额度 %d %s", st, b)
	}
	q1 := decode[struct{ ID string }](t, b).ID
	if st, again := e.grantQuotaBody(body, key); st != http.StatusCreated || decode[struct{ ID string }](t, again).ID != q1 {
		t.Fatalf("同键重放应回同一笔 %s：%d %s", q1, st, again)
	}
	if n := s.count(`SELECT count(*) FROM reseller_discount_quotas WHERE reseller_id = ?`, e.resUID); n != 1 {
		t.Fatalf("同键重放不应多发：%d 笔", n)
	}
	// 9 折的额度比平时 8 折还贵：定价不用它，分销中心也不显示
	st, b = e.grantQuota(1000, 10000)
	if st != http.StatusCreated {
		t.Fatalf("发第二笔 %d %s", st, b)
	}
	q2 := decode[struct{ ID string }](t, b).ID
	if _, b := s.api(s.pub, e.resTok, http.MethodGet, "/v1/me/reseller", ""); !strings.Contains(b, `"remaining":2500`) || strings.Contains(b, q2) || strings.Contains(b, "仅后台可见") || strings.Contains(b, `"note"`) {
		t.Fatalf("分销中心应只显示 5 折那笔、剩 2500，不带后台备注：%s", b)
	}

	// 开 3 份：10×0.5 + 10×0.5 + (5×0.5 + 5×0.8) = 5.00 + 5.00 + 6.50 = 16.50（平时要 24.00），额度正好用完
	before := e.balance(e.resUID)
	subs, total := e.openN(3)
	if total != 1650 || e.balance(e.resUID) != before-1650 {
		t.Fatalf("跨边界合计应 1650：%d，余额 %d → %d", total, before, e.balance(e.resUID))
	}
	if n := s.count(`SELECT count(*) FROM orders o JOIN subscriptions s ON s.source_order_id = o.id
		WHERE s.id::text = ANY(string_to_array(?, ',')) AND o.total_amount = CASE WHEN s.id::text = ? THEN 6.50 ELSE 5.00 END`,
		strings.Join(subs, ","), subs[2]); n != 3 {
		t.Fatalf("三张单应是 5.00、5.00、6.50，对上 %d 张", n)
	}
	_, items := e.quotas()
	if q := items[q1]; q.Used != 2500 || q.Remaining != 0 || q.Orders != 3 || q.State != "used_up" {
		t.Fatalf("5 折额度应用完：%+v", q)
	}
	if q := items[q2]; q.Used != 0 || q.State != "active" {
		t.Fatalf("9 折额度不该被用：%+v", q)
	}
	if _, b := s.api(s.pub, e.resTok, http.MethodGet, "/v1/me/reseller", ""); strings.Contains(b, q1) {
		t.Fatalf("用完的额度分销中心不再显示：%s", b)
	}

	// 用完后的下一份回到平时 8 折
	extra, total := e.openN(1)
	if total != 800 {
		t.Fatalf("额度用完按 8 折：%d", total)
	}

	// 销毁第一份（客户还没用过，原数退 5.00）：额度全还 10.00
	if refund := e.destroy(subs[0]); refund != 500 {
		t.Fatalf("待激活原数退回 500：%d", refund)
	}
	if _, items := e.quotas(); items[q1].Remaining != 1000 || items[q1].Orders != 2 {
		t.Fatalf("销毁后额度应还回 1000：%+v", items[q1])
	}

	// 礼品卡兑换也先吃额度：剩 10.00 原价，兑一张 ¥10 扣 5.00
	ids, quote := e.open(e.resTok, 1)
	if quote != 800 {
		t.Fatalf("开卡参考价按平时折扣：%d", quote)
	}
	_, codes := e.reveal(e.resTok, ids...)
	before = e.balance(e.resUID)
	if st, b := e.shopRedeem(codes[ids[0]], randHex(64)); st != http.StatusOK || e.balance(e.resUID) != before-500 {
		t.Fatalf("兑换应扣 500：%d %s，余额 %d → %d", st, b, before, e.balance(e.resUID))
	}
	// 卡上与兑换审计记实扣 5.00，不是平时价 8.00
	if n := s.count(`SELECT count(*) FROM reseller_gift_cards WHERE id = ? AND unit_price = 5.00`, ids[0]); n != 1 {
		t.Fatalf("卡上应记实扣 5.00")
	}
	if n := s.count(`SELECT count(*) FROM audit_events WHERE action = 'reseller.gift_card_redeemed' AND resource_id = ? AND data->>'unit_price' = '5.00'`, ids[0]); n != 1 {
		t.Fatalf("兑换审计应记实扣 5.00")
	}

	// 销毁第三份（跨边界那一单，原数退 6.50）：它用的 5.00 额度全还
	if refund := e.destroy(subs[2]); refund != 650 {
		t.Fatalf("待激活原数退回 650：%d", refund)
	}
	if _, items := e.quotas(); items[q1].Remaining != 500 {
		t.Fatalf("应剩 500：%+v", items[q1])
	}

	// 续第二份：报价与实续一致，5×0.5 + 5×0.8 = 6.50
	body = `{"subscription_ids":["` + subs[1] + `"]}`
	st, b = s.api(s.pub, e.resTok, http.MethodPost, "/v1/me/reseller/renew/quote", body)
	if st != http.StatusOK || !strings.Contains(b, `"total":650`) {
		t.Fatalf("续费报价应 650：%d %s", st, b)
	}
	before = e.balance(e.resUID)
	st, b = s.api(s.pub, e.resTok, http.MethodPost, "/v1/me/reseller/renew", body)
	if (st != http.StatusOK && st != http.StatusCreated) || !strings.Contains(b, `"total":650`) || e.balance(e.resUID) != before-650 {
		t.Fatalf("续费应扣 650：%d %s", st, b)
	}
	if _, items := e.quotas(); items[q1].Remaining != 0 || items[q1].Used != 2500 {
		t.Fatalf("续费后额度用完：%+v", items[q1])
	}

	// 关回开关：额度还在库里，但开通按平时 8 折，不写用量，分销中心不显示，后台不给发
	before = e.balance(e.resUID)
	n := uses()
	if st, b := s.api(s.adm, e.admTok, http.MethodPost, "/v1/switches/"+settingssvc.SwitchReleaseResellerDiscountQuota, `{"enabled":false,"reason":"测试关回去"}`); st != http.StatusOK {
		t.Fatalf("关开关 %d %s", st, b)
	}
	if st, b := s.api(s.adm, e.admTok, http.MethodPost, "/v1/resellers/"+e.resUID.String()+"/discount-quotas/"+q2+"/revoke", ""); st != http.StatusNoContent {
		t.Fatalf("开关关着也能停用（只是收紧）：%d %s", st, b)
	}
	s.enableSwitch(e.admTok, settingssvc.SwitchReleaseResellerDiscountQuota)
	if st, b := e.grantQuota(5000, 1000); st != http.StatusCreated {
		t.Fatalf("再发一笔 %d %s", st, b)
	}
	if st, b := s.api(s.adm, e.admTok, http.MethodPost, "/v1/switches/"+settingssvc.SwitchReleaseResellerDiscountQuota, `{"enabled":false,"reason":"测试关回去"}`); st != http.StatusOK {
		t.Fatalf("关开关 %d %s", st, b)
	}
	if _, total := e.openN(1); total != 800 || uses() != n || e.balance(e.resUID) != before-800 {
		t.Fatalf("开关关着按 8 折、不写用量：%d，用量 %d → %d", total, n, uses())
	}
	if _, b := s.api(s.pub, e.resTok, http.MethodGet, "/v1/me/reseller", ""); !strings.Contains(b, `"discount_quotas":[]`) {
		t.Fatalf("开关关着分销中心不显示额度：%s", b)
	}
	if st, b := s.api(s.adm, e.admTok, http.MethodPost, "/v1/resellers/"+e.resUID.String()+"/discount-quotas/"+q2+"/revoke", ""); st != http.StatusConflict {
		t.Fatalf("已停用的再停应 409：%d %s", st, b)
	}
	_ = extra
	s.assertLedgerBalanced()
}
