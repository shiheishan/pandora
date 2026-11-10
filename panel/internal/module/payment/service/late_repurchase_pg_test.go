package service

import (
	"context"
	"errors"
	"testing"
	"time"

	ledgersvc "github.com/aegispanel/aegis/internal/module/ledger/service"
	"github.com/google/uuid"
)

// 迟到款自动重买出错或记不上（写了一半）时只撤回重买那一段：转入余额留着、入账照常成功、通知照发。
func TestRepurchaseFailureKeepsBalance(t *testing.T) {
	for _, tc := range []struct {
		name string
		fn   func(ctx context.Context, e *env, in LateRepurchase) (LateRepurchased, error)
	}{
		{"出错", func(ctx context.Context, e *env, in LateRepurchase) (LateRepurchased, error) {
			// 先写点东西再出错：保存点要把它撤掉
			if err := e.exec(ctx, `UPDATE late_payment_cases SET resolution_reason = '桩写过的原因' WHERE order_id = ?`, in.OrderID); err != nil {
				return LateRepurchased{}, err
			}
			return LateRepurchased{}, errors.New("桩：重买出错")
		}},
		{"新单不存在", func(context.Context, *env, LateRepurchase) (LateRepurchased, error) {
			// 外键失败：语句出错后保存点照样能把事务救回来
			return LateRepurchased{OrderID: uuid.Must(uuid.NewV7()), OrderNo: "AO-none"}, nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, ctx := newEnv(t)
			e.settler.mu.Lock()
			e.settler.repurchase = func(ctx context.Context, in LateRepurchase) (LateRepurchased, error) { return tc.fn(ctx, e, in) }
			e.settler.mu.Unlock()
			user, orderID := releasedWebhook(t, e, ctx, NotPayable(CaseReleasedOrder, "cancelled"))

			var lstatus, reason string
			var rid *uuid.UUID
			if err := e.row(ctx, `SELECT status, resolution_reason, repurchase_order_id FROM late_payment_cases WHERE order_id = ?`, orderID).
				Scan(&lstatus, &reason, &rid); err != nil {
				t.Fatal(err)
			}
			if lstatus != string(LateApplied) || reason != releasedApplyReason || rid != nil {
				t.Fatalf("案 status=%s reason=%q repurchase=%v", lstatus, reason, rid)
			}
			if !e.accountBalance(t, ctx, ledgersvc.UserAccount(ledgersvc.UserBalance, user)).Equal(dec("9.90")) {
				t.Fatal("钱应留在余额")
			}
			got, err := e.svc.LateAppliedForNotify(ctx, time.Time{}, uuid.Nil, 1000)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, c := range got {
				found = found || c.UserID == user
			}
			if !found {
				t.Fatal("没重买时应照发「已转入余额」通知")
			}
		})
	}
}
