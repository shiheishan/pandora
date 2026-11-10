package app

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/testkit"
)

// moneyPathTables 是钱的真实路径用例前要清的表（CASCADE 带走订单行、预留、子表）；同包别的用例不碰这些表。
var moneyPathTables = []string{
	"orders", "late_payment_cases", "payment_events", "payments", "payment_intents",
	"balance_holds", "subscriptions", "ledger_entries", "ledger_transactions", "ledger_accounts",
	"notification_events", "notification_deliveries", "notification_inbox", "notify_scan_cursors",
}

// 迟到付款自动转余额（真实路径 B1）：门户真接口下单、发起易支付、取消（取消前向假网关查单，未付），
// 之后渠道的成功回调带真签名经真路由推进来 → 进挂账并当场转入余额；notify 扫描后用户与管理员群组各一条通知；
// 账本每科目、每笔交易都平；同一回调重推不重复入账。
// 跑法：PANDORA_TEST_DATABASE_URL=… go test ./internal/app -run TestLatePaymentRealPath
func TestLatePaymentRealPath(t *testing.T) {
	s := newStack(t)
	testkit.Truncate(t, s.db, moneyPathTables...)
	gw := newFakeGateway(t)
	code := s.epayProvider(gw.srv.URL)
	planID, priceID := s.plan(1000)
	adminID, _ := s.admin()
	chat := int64(-100777)
	token := "123456:fake-token"
	if err := s.svc.settings.SetTelegram(asAdmin(adminID), settingssvc.TelegramUpdate{
		Enabled: true, BotUsername: "pandora_test_bot", BotToken: &token, AdminChatSet: true, AdminChatID: &chat,
	}); err != nil {
		t.Fatal(err)
	}
	userID, tok := s.user()

	orderID, outTradeNo := s.buyAndPay(tok, planID, priceID, code)
	gw.mode.Store(gwUnpaid)
	if st, body := s.api(s.pub, tok, http.MethodPost, "/v1/orders/"+orderID.String()+"/cancel", ""); st != http.StatusOK {
		t.Fatalf("取消 %d %s", st, body)
	}
	if gw.queries.Load() != 1 {
		t.Fatalf("取消前应向渠道查一次单，查了 %d 次", gw.queries.Load())
	}

	// 取消之后才到的回调：渠道回 success，钱进挂账并当场转入余额
	if st, body := s.epayCallback(code, "EP-LATE-1", outTradeNo, 1000); st != http.StatusOK || body != "success" {
		t.Fatalf("迟到回调 %d %s", st, body)
	}
	var caseID uuid.UUID
	var status, kind string
	s.scan(`SELECT id, status, case_kind FROM late_payment_cases WHERE order_id = ?`, []any{orderID}, &caseID, &status, &kind)
	if status != "applied" || kind != "released_order" {
		t.Fatalf("挂账案应为 released_order 且已转入余额，得到 %s / %s", kind, status)
	}
	var orderStatus string
	s.scan(`SELECT status FROM orders WHERE id = ?`, []any{orderID}, &orderStatus)
	if orderStatus != "cancelled" {
		t.Fatalf("订单仍应是已取消，得到 %s", orderStatus)
	}
	if n := s.count(`SELECT count(*) FROM subscriptions WHERE user_id = ?`, userID); n != 0 {
		t.Fatalf("迟到付款不开通，得到 %d 份订阅", n)
	}
	balance := func() int64 {
		t.Helper()
		st, body := s.api(s.pub, tok, http.MethodGet, "/v1/me/balance", "")
		if st != http.StatusOK {
			t.Fatalf("钱包 %d %s", st, body)
		}
		return decode[struct {
			Balance int64 `json:"balance"`
		}](t, body).Balance
	}
	if b := balance(); b != 1000 {
		t.Fatalf("用户钱包应为 1000 分，得到 %d", b)
	}
	if n := s.count(`SELECT count(*) FROM ledger_transactions WHERE kind = 'late_payment_applied'`); n != 1 {
		t.Fatalf("late_payment_applied %d 笔", n)
	}
	s.assertLedgerBalanced()

	// notify 扫描：用户一条、管理员群组一条（Telegram 投递只入表、不真发）
	if _, err := s.svc.notify.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"late-applied:" + caseID.String(), "admin-late-applied:" + caseID.String()} {
		if n := s.count(`SELECT count(*) FROM notification_events WHERE dedupe_key = ?`, key); n != 1 {
			t.Fatalf("通知 %s 应有 1 条，得到 %d", key, n)
		}
	}
	if n := s.count(`SELECT count(*) FROM notification_deliveries WHERE template_code = 'admin.late_applied' AND channel = 'telegram'`); n != 1 {
		t.Fatalf("管理员群组 Telegram 投递应有 1 条，得到 %d", n)
	}
	if n := s.count(`SELECT count(*) FROM notification_inbox WHERE template_code = 'order.late_applied' AND user_id = ?`, userID); n != 1 {
		t.Fatalf("用户应有一条迟到付款到账站内信，得到 %d", n)
	}
	// 再扫一轮不重复
	if _, err := s.svc.notify.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := s.count(`SELECT count(*) FROM notification_events WHERE dedupe_key LIKE '%late-applied:%'`); n != 2 {
		t.Fatalf("再扫一轮不应多写，得到 %d", n)
	}

	// 渠道重推同一笔：回 success，不再开案、不再入账
	if st, body := s.epayCallback(code, "EP-LATE-1", outTradeNo, 1000); st != http.StatusOK || body != "success" {
		t.Fatalf("重推 %d %s", st, body)
	}
	if n := s.count(`SELECT count(*) FROM late_payment_cases WHERE order_id = ?`, orderID); n != 1 {
		t.Fatalf("重推不应再开案，得到 %d", n)
	}
	if b := balance(); b != 1000 {
		t.Fatalf("重推后钱包仍应 1000 分，得到 %d", b)
	}
	s.assertLedgerBalanced()
}
