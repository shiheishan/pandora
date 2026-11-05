package service

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	ledgersvc "github.com/aegispanel/aegis/internal/module/ledger/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 期初佣金：余额里的一笔佣金搬回可提现佣金科目，可用佣金口径加上它，可再转回余额；只能搬一次。
func TestImportOpening(t *testing.T) {
	e, ctx := newEnv(t)
	admin, user := newUser(t, e, ctx), newUser(t, e, ctx)
	actx := adminCtx(ctx, admin)
	// 先给余额 30（模拟迁入时旧站余额与佣金一起并进余额）
	if _, err := e.ledger.Post(ctx, ledgersvc.Posting{
		Kind: ledgersvc.KindGiftCardBalance, SourceType: "gift_card_code", SourceID: uuid.New(), Memo: "测试：迁入余额",
		Legs: []ledgersvc.Leg{
			{Account: ledgersvc.PlatformAccount(ledgersvc.PlatformRevenue, ledgersvc.RefMain), Direction: ledgersvc.Debit, Amount: dec2("30.00")},
			{Account: ledgersvc.UserAccount(ledgersvc.UserBalance, user), Direction: ledgersvc.Credit, Amount: dec2("30.00")},
		},
	}); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{"0", "-1.00", "0.001"} {
		if _, err := e.svc.ImportOpening(actx, user, dec2(bad), OpeningSourceXboard); errCode(err) != errs.ValidationFailed {
			t.Fatalf("金额 %s 应 422: %v", bad, err)
		}
	}
	if _, err := e.svc.ImportOpening(actx, user, dec2("1.00"), "other"); errCode(err) != errs.ValidationFailed {
		t.Fatalf("来源不认识应 422: %v", err)
	}
	// 余额只有 30，搬 30.01 不行
	if _, err := e.svc.ImportOpening(actx, user, dec2("30.01"), OpeningSourceXboard); !errors.Is(err, ErrOpeningInsufficient) {
		t.Fatalf("余额不够应拒绝: %v", err)
	}

	moved, err := e.svc.ImportOpening(actx, user, dec2("12.50"), OpeningSourceXboard)
	if err != nil || !moved {
		t.Fatalf("搬回佣金: moved=%v err=%v", moved, err)
	}
	if bal := accountBalance(t, e, ctx, user, ledgersvc.UserBalance); !bal.Equal(dec2("17.50")) {
		t.Fatalf("余额科目 %s", bal)
	}
	if bal := accountBalance(t, e, ctx, user, ledgersvc.UserCommissionAvailable); !bal.Equal(dec2("12.50")) {
		t.Fatalf("可提现佣金科目 %s", bal)
	}
	// 再搬一次：已记过，什么都不变
	moved, err = e.svc.ImportOpening(actx, user, dec2("12.50"), OpeningSourceXboard)
	if err != nil || moved {
		t.Fatalf("重复搬应跳过: moved=%v err=%v", moved, err)
	}
	if bal := accountBalance(t, e, ctx, user, ledgersvc.UserCommissionAvailable); !bal.Equal(dec2("12.50")) {
		t.Fatalf("重复后可提现佣金科目 %s", bal)
	}

	mc, err := e.svc.MyCommission(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	if !mc.Summary.Available.Equal(dec2("12.50")) || !mc.Summary.TotalEarned.Equal(dec2("12.50")) {
		t.Fatalf("汇总 available=%s total=%s", mc.Summary.Available, mc.Summary.TotalEarned)
	}

	// 可以像别的可提现佣金一样转回余额，转光后不能再转
	uctx := userCtx(ctx, user)
	if _, err := e.svc.TransferToBalance(uctx, user, dec2("12.50")); err != nil {
		t.Fatalf("转回余额: %v", err)
	}
	if _, err := e.svc.TransferToBalance(uctx, user, dec2("0.01")); !errors.Is(err, ErrTransferInsufficient) {
		t.Fatalf("转光后再转应拒绝: %v", err)
	}
	if bal := accountBalance(t, e, ctx, user, ledgersvc.UserBalance); !bal.Equal(dec2("30.00")) {
		t.Fatalf("转回后余额 %s", bal)
	}
}
