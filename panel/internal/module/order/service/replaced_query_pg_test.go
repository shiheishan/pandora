package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	ledgersvc "github.com/aegispanel/aegis/internal/module/ledger/service"
)

// 换过线路的单：旧线路 A、新线路 B 各收了一笔 10.00，回调都丢了。查单、取消前核对、巡检都要把两笔都补记：
// 一笔结清订单，另一笔进挂账（excess_capture），钱不丢、订单只结一次。

type replacedOrder struct {
	order        uuid.UUID
	user         uuid.UUID
	oldID, newID uuid.UUID
	oldCh, newCh *atomic.Int32
	oldCode      string
	oldOTN       string
}

// newReplacedOrder 建一张 10.00 的单：先在 A 发起（A 查回没有这笔单），换到 B。两条线路都先回未付。
func newReplacedOrder(t *testing.T, e *env, ctx context.Context) replacedOrder {
	t.Helper()
	var a, b atomic.Int32
	a.Store(4)
	ca, cb := payCode(), payCode()
	e.mkEpayProvider(t, ctx, ca, fakeEpayQuery(t, &a).URL)
	e.mkEpayProvider(t, ctx, cb, fakeEpayQuery(t, &b).URL)
	user := e.mkUser(t, ctx)
	plan, _, price := e.mkPlan(t, ctx, 1000, "month")
	order := e.buyNew(t, ctx, user, plan, price, Checkout{}).OrderID
	total := int64(1000)
	in := PayInput{OrderID: order, Provider: ca, ExpectedTotalCents: &total}
	first, err := e.svc.Pay(asUser(ctx, user), in)
	if err != nil {
		t.Fatal(err)
	}
	in.Provider, in.ReplaceIntentID = cb, first.IntentID
	second, err := e.svc.Pay(asUser(ctx, user), in)
	if err != nil {
		t.Fatal(err)
	}
	a.Store(0)
	return replacedOrder{order: order, user: user, oldID: first.IntentID, newID: second.IntentID, oldCh: &a, newCh: &b,
		oldCode: ca, oldOTN: first.OutTradeNo}
}

// assertBothRecorded：两笔收款都落库，订单只结一次（order_paid 1 笔），多出的那笔进挂账，账本无漂移。
func assertBothRecorded(t *testing.T, e *env, ctx context.Context, r replacedOrder) {
	t.Helper()
	if n := e.count(t, ctx, `SELECT count(*) FROM payments WHERE order_id=?`, r.order); n != 2 {
		t.Fatalf("收款 %d 笔，应为 2（旧线路那笔没补记）", n)
	}
	if n := e.txnCount(t, ctx, ledgersvc.KindOrderPaid, r.order); n != 1 {
		t.Fatalf("order_paid %d 笔，应为 1", n)
	}
	if n := e.count(t, ctx, `SELECT count(*) FROM late_payment_cases WHERE order_id=? AND case_kind='excess_capture' AND amount=10.00`, r.order); n != 1 {
		t.Fatalf("excess_capture 挂账 %d 个，应为 1", n)
	}
	if st := e.order(t, ctx, r.order).Status; st != StatusFulfilled {
		t.Fatalf("订单应已履约，得到 %s", st)
	}
	e.assertNoDrift(t, ctx)
}

// 查单：新线路先付清并结清订单，旧线路又收了钱；用户再查一次要把旧线路那笔补进挂账，再查不多记，
// 旧线路的回调迟到也不多记。真提交环境（各笔各自提交）与测试事务里各跑一遍。
func TestQueryRecordsReplacedIntentAfterPaid(t *testing.T) {
	for name, mk := range map[string]func(*testing.T) (*env, context.Context){"tx": newEnv, "commit": newCommitEnv} {
		t.Run(name, func(t *testing.T) {
			e, ctx := mk(t)
			r := newReplacedOrder(t, e, ctx)
			r.newCh.Store(1)
			if _, err := e.svc.Query(asUser(ctx, r.user), r.order); err != nil {
				t.Fatal(err)
			}
			r.oldCh.Store(1)
			for i := 0; i < 2; i++ {
				if _, err := e.svc.Query(asUser(ctx, r.user), r.order); err != nil {
					t.Fatal(err)
				}
			}
			assertBothRecorded(t, e, ctx, r)
			if _, err := e.payments.HandleWebhook(ctx, r.oldCode, epayInbound("EP-"+r.oldOTN, r.oldOTN, 1000)); err != nil {
				t.Fatalf("迟到回调: %v", err)
			}
			assertBothRecorded(t, e, ctx, r)
		})
	}
}

// 取消前核对：两条线路都收了钱、回调都丢了，用户点取消；两笔都补记，取消被拒（订单已支付）。
func TestCancelRecordsBothChannelsPaid(t *testing.T) {
	e, ctx := newEnv(t)
	r := newReplacedOrder(t, e, ctx)
	r.oldCh.Store(1)
	r.newCh.Store(1)
	if _, err := e.svc.Cancel(asUser(ctx, r.user), CancelInput{OrderID: r.order}); !errors.Is(err, ErrAlreadyPaid) {
		t.Fatalf("两条线路都收了钱时取消应被拒，得到 %v", err)
	}
	assertBothRecorded(t, e, ctx, r)
}

// 巡检：没人查单时，被替换的旧意图照样在有限的巡检里查到迟到款、补进挂账；之后再巡检（查满次数前还会认领它）不多记。
func TestPatrolRecordsReplacedIntentAfterPaid(t *testing.T) {
	e, ctx := newEnv(t)
	r := newReplacedOrder(t, e, ctx)
	r.newCh.Store(1)
	if _, err := e.svc.Query(asUser(ctx, r.user), r.order); err != nil {
		t.Fatal(err)
	}
	r.oldCh.Store(1)
	for i := 0; i < 2; i++ {
		if err := e.exec(ctx, `UPDATE payment_intents SET next_query_at = now() - interval '1 minute' WHERE id = ?`, r.oldID); err != nil {
			t.Fatal(err)
		}
		patrolUntilIdle(t, e, ctx)
		assertBothRecorded(t, e, ctx, r)
	}
}

// 巡检的边界：超过 24 小时的、查满次数的、订单没换过线路（只是取消了）的已取消意图都不认领。
func TestPatrolSkipsUnreplacedOrStaleCancelledIntents(t *testing.T) {
	for name, setup := range map[string]string{
		"stale":     `UPDATE payment_intents SET created_at = now() - interval '25 hours', next_query_at = now() - interval '1 minute' WHERE id = ?`,
		"exhausted": `UPDATE payment_intents SET query_attempts = 6, next_query_at = now() - interval '1 minute' WHERE id = ?`,
		"due":       `UPDATE payment_intents SET next_query_at = now() - interval '1 minute' WHERE id = ?`,
	} {
		t.Run(name, func(t *testing.T) {
			e, ctx := newEnv(t)
			r := newReplacedOrder(t, e, ctx)
			r.newCh.Store(1)
			if _, err := e.svc.Query(asUser(ctx, r.user), r.order); err != nil {
				t.Fatal(err)
			}
			r.oldCh.Store(1)
			if err := e.exec(ctx, setup, r.oldID); err != nil {
				t.Fatal(err)
			}
			patrolUntilIdle(t, e, ctx)
			want := int64(0)
			if name == "due" {
				want = 1 // 对照：同样的单，到期又在窗口内就补记
			}
			if n := e.count(t, ctx, `SELECT count(*) FROM late_payment_cases WHERE order_id=?`, r.order); n != want {
				t.Fatalf("挂账 %d 个，应为 %d", n, want)
			}
		})
	}
	t.Run("cancelled_order", func(t *testing.T) {
		e, ctx := newEnv(t)
		var a atomic.Int32
		ca := payCode()
		e.mkEpayProvider(t, ctx, ca, fakeEpayQuery(t, &a).URL)
		user := e.mkUser(t, ctx)
		plan, _, price := e.mkPlan(t, ctx, 1000, "month")
		order := e.buyNew(t, ctx, user, plan, price, Checkout{}).OrderID
		it, err := e.svc.Pay(asUser(ctx, user), PayInput{OrderID: order, Provider: ca})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.Cancel(asUser(ctx, user), CancelInput{OrderID: order}); err != nil {
			t.Fatal(err)
		}
		if err := e.exec(ctx, `UPDATE payment_intents SET next_query_at = now() - interval '1 minute' WHERE id = ?`, it.IntentID); err != nil {
			t.Fatal(err)
		}
		before := e.count(t, ctx, `SELECT query_attempts FROM payment_intents WHERE id=?`, it.IntentID)
		patrolUntilIdle(t, e, ctx)
		if after := e.count(t, ctx, `SELECT query_attempts FROM payment_intents WHERE id=?`, it.IntentID); after != before {
			t.Fatalf("没换过线路的已取消意图不应巡检（query_attempts %d → %d）", before, after)
		}
	})
}

// patrolUntilIdle 跑巡检直到没有可认领的意图（同库别的用例提交的意图也可能被认领，所以多跑几轮）。
func patrolUntilIdle(t *testing.T, e *env, ctx context.Context) {
	t.Helper()
	for i := 0; i < 20; i++ {
		stats, err := e.payments.ReconcileDue(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if stats.Queried == 0 {
			return
		}
	}
	t.Fatal("巡检 20 轮仍有可认领的意图")
}
