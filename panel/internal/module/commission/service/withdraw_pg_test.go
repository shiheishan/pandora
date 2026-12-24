package service

import (
	"bytes"
	"errors"
	"testing"
	"time"

	ledgersvc "github.com/aegispanel/aegis/internal/module/ledger/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/google/uuid"
)

// 这些用例都在测试事务里跑：只断言 Go 层先挡下的错误，不触发会让事务中止的 SQL 错误。

func TestRequestWithdrawalRules(t *testing.T) {
	e, ctx := newEnv(t)
	admin := newUser(t, e, ctx)
	setConfig(t, e, ctx, admin, 10, 0, "10.00", "every_order")
	referrer, buyer := newUser(t, e, ctx), newUser(t, e, ctx)
	if amt := accrueAvailable(t, e, ctx, referrer, buyer, "200.00"); !amt.Equal(dec2("20.00")) {
		t.Fatalf("佣金 %s", amt)
	}
	uctx := userCtx(ctx, referrer)

	// 没有任何佣金
	poor := newUser(t, e, ctx)
	if _, err := e.svc.RequestWithdrawal(userCtx(ctx, poor), poor, dec2("10.00"), "alipay", "alipay p@example.test"); !errors.Is(err, ErrNoCommission) {
		t.Fatalf("没有佣金应拒绝: %v", err)
	}
	if _, err := e.svc.RequestWithdrawal(uctx, referrer, dec2("5.00"), "alipay", "alipay a@example.test"); !errors.Is(err, ErrWithdrawTooSmall) {
		t.Fatalf("低于最低额应拒绝: %v", err)
	}
	if _, err := e.svc.RequestWithdrawal(uctx, referrer, dec2("20.01"), "alipay", "alipay a@example.test"); !errors.Is(err, ErrWithdrawTooMuch) {
		t.Fatalf("超过可提现应拒绝: %v", err)
	}
	if _, err := e.svc.RequestWithdrawal(uctx, referrer, dec2("15.00"), "alipay", "   "); errCode(err) != errs.ValidationFailed {
		t.Fatalf("空收款方式应 422: %v", err)
	}
	if _, err := e.svc.RequestWithdrawal(uctx, referrer, dec2("10.001"), "alipay", "alipay a@example.test"); errCode(err) != errs.ValidationFailed {
		t.Fatalf("三位小数应 422: %v", err)
	}

	id, err := e.svc.RequestWithdrawal(uctx, referrer, dec2("15.00"), "alipay", " alipay a@example.test ")
	if err != nil {
		t.Fatalf("提现申请: %v", err)
	}
	var status string
	var sealed []byte
	if err := e.row(ctx, `SELECT status, payout_sealed FROM withdrawals WHERE id = ? AND user_id = ?`, id, referrer).Scan(&status, &sealed); err != nil {
		t.Fatal(err)
	}
	if status != WithdrawalRequested || len(sealed) == 0 || bytes.Contains(sealed, []byte("alipay")) {
		t.Fatalf("申请行不对: status=%s sealed=%q", status, sealed)
	}
	var n int
	if err := e.row(ctx, `SELECT count(*) FROM audit_events WHERE action = ? AND resource_id = ?`, ActionWithdrawalRequested, id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("申请审计 %d 条 err=%v", n, err)
	}
	// 提现申请不动账
	if bal := accountBalance(t, e, ctx, referrer, ledgersvc.UserCommissionAvailable); !bal.Equal(dec2("20.00")) {
		t.Fatalf("申请后可提现佣金科目 %s", bal)
	}

	// 已有在途申请
	if _, err := e.svc.RequestWithdrawal(uctx, referrer, dec2("10.00"), "alipay", "alipay a@example.test"); !errors.Is(err, ErrWithdrawPending) {
		t.Fatalf("在途时再申请应拒绝: %v", err)
	}
}

func TestReviewAndPay(t *testing.T) {
	e, ctx := newEnv(t)
	admin := newUser(t, e, ctx)
	setConfig(t, e, ctx, admin, 10, 0, "10.00", "every_order")
	referrer, buyer := newUser(t, e, ctx), newUser(t, e, ctx)
	accrueAvailable(t, e, ctx, referrer, buyer, "200.00")
	id, err := e.svc.RequestWithdrawal(userCtx(ctx, referrer), referrer, dec2("15.00"), "alipay", "alipay a@example.test")
	if err != nil {
		t.Fatal(err)
	}
	actx := adminCtx(ctx, admin)

	if _, err := e.svc.ReviewWithdrawal(ctx, id, true, ""); errCode(err) != errs.Unauthorized {
		t.Fatalf("没有登录主体应 401: %v", err)
	}
	if _, err := e.svc.ReviewWithdrawal(actx, uuid.New(), true, ""); !errors.Is(err, ErrWithdrawalNotFound) {
		t.Fatalf("不存在的申请应 404: %v", err)
	}
	if _, err := e.svc.ReviewWithdrawal(actx, id, true, "顺便说一句"); errCode(err) != errs.ValidationFailed {
		t.Fatalf("批准带理由应 422: %v", err)
	}
	st, err := e.svc.ReviewWithdrawal(actx, id, true, "")
	if err != nil || st != WithdrawalApproved {
		t.Fatalf("批准: %s %v", st, err)
	}
	if _, err := e.svc.ReviewWithdrawal(actx, id, false, "改主意"); !errors.Is(err, ErrWithdrawalHandled) {
		t.Fatalf("已批准的再审应拒绝: %v", err)
	}
	if err := e.svc.MarkWithdrawalPaid(actx, id, "  ", nil); errCode(err) != errs.ValidationFailed {
		t.Fatalf("空流水号应 422: %v", err)
	}
	if err := e.svc.MarkWithdrawalPaid(actx, id, "TX-0001", nil); err != nil {
		t.Fatalf("打款: %v", err)
	}

	var (
		status, ref     string
		payoutTxn       *uuid.UUID
		reviewer, payer *uuid.UUID
	)
	if err := e.row(ctx, `SELECT status, payout_reference, payout_txn_id, reviewed_by, paid_by FROM withdrawals WHERE id = ?`, id).
		Scan(&status, &ref, &payoutTxn, &reviewer, &payer); err != nil {
		t.Fatal(err)
	}
	if status != WithdrawalPaid || ref != "TX-0001" || payoutTxn == nil || reviewer == nil || *reviewer != admin || payer == nil || *payer != admin {
		t.Fatalf("打款后行不对: %s %s %v %v %v", status, ref, payoutTxn, reviewer, payer)
	}
	if bal := accountBalance(t, e, ctx, referrer, ledgersvc.UserCommissionAvailable); !bal.Equal(dec2("5.00")) {
		t.Fatalf("打款后可提现佣金科目 %s", bal)
	}
	var kind string
	if err := e.row(ctx, `SELECT kind FROM ledger_transactions WHERE id = ?`, *payoutTxn).Scan(&kind); err != nil || kind != "commission_paid" {
		t.Fatalf("打款交易 kind=%s err=%v", kind, err)
	}
	if err := e.svc.MarkWithdrawalPaid(actx, id, "TX-0002", nil); !errors.Is(err, ErrWithdrawalNotPayable) {
		t.Fatalf("重复打款应拒绝: %v", err)
	}

	mc, err := e.svc.MyCommission(ctx, referrer)
	if err != nil {
		t.Fatal(err)
	}
	s := mc.Summary
	if !s.Available.Equal(dec2("5.00")) || !s.Settled.Equal(dec2("15.00")) || !s.Withdrawing.IsZero() {
		t.Fatalf("汇总 available=%s settled=%s withdrawing=%s", s.Available, s.Settled, s.Withdrawing)
	}
	if len(mc.Withdrawals) != 1 || mc.Withdrawals[0].Status != WithdrawalPaid || mc.Withdrawals[0].CompletedAt == nil {
		t.Fatalf("提现记录 %+v", mc.Withdrawals)
	}
}

// 待审核的直接记打款（xiaobai 12-24 定「通过」与「记录打款」合成一步）：审核人与打款人都是他、只记一笔账、
// 再打或再驳都拒绝；校验不过时整单原样，仍可驳回。
func TestPayRequestedInOneStep(t *testing.T) {
	e, ctx := newEnv(t)
	admin := newUser(t, e, ctx)
	setConfig(t, e, ctx, admin, 10, 0, "10.00", "every_order")
	referrer, buyer := newUser(t, e, ctx), newUser(t, e, ctx)
	accrueAvailable(t, e, ctx, referrer, buyer, "200.00")
	id, err := e.svc.RequestWithdrawal(userCtx(ctx, referrer), referrer, dec2("15.00"), "alipay", "alipay a@example.test")
	if err != nil {
		t.Fatal(err)
	}
	actx := adminCtx(ctx, admin)

	if err := e.svc.MarkWithdrawalPaid(actx, id, " ", nil); errCode(err) != errs.ValidationFailed {
		t.Fatalf("空流水号应 422: %v", err)
	}
	usdt := dec2("2.00")
	if err := e.svc.MarkWithdrawalPaid(actx, id, "TX-1", &usdt); errCode(err) != errs.ValidationFailed {
		t.Fatalf("非 USDT 带实付数量应 422: %v", err)
	}
	var status string
	var reviewer, payer *uuid.UUID
	var reviewedAt *time.Time
	load := func() {
		t.Helper()
		if err := e.row(ctx, `SELECT status, reviewed_by, paid_by, reviewed_at FROM withdrawals WHERE id = ?`, id).
			Scan(&status, &reviewer, &payer, &reviewedAt); err != nil {
			t.Fatal(err)
		}
	}
	if load(); status != WithdrawalRequested || reviewer != nil || reviewedAt != nil {
		t.Fatalf("校验不过应原样留在待审核: %s %v %v", status, reviewer, reviewedAt)
	}

	if err := e.svc.MarkWithdrawalPaid(actx, id, "TX-1", nil); err != nil {
		t.Fatalf("待审核直接记打款: %v", err)
	}
	if load(); status != WithdrawalPaid || reviewer == nil || *reviewer != admin || payer == nil || *payer != admin || reviewedAt == nil {
		t.Fatalf("打款后行不对: %s %v %v %v", status, reviewer, payer, reviewedAt)
	}
	if err := e.svc.MarkWithdrawalPaid(actx, id, "TX-2", nil); !errors.Is(err, ErrWithdrawalNotPayable) {
		t.Fatalf("重复打款应拒绝: %v", err)
	}
	if _, err := e.svc.ReviewWithdrawal(actx, id, false, "改主意"); !errors.Is(err, ErrWithdrawalHandled) {
		t.Fatalf("已打款再驳回应拒绝: %v", err)
	}
	if bal := accountBalance(t, e, ctx, referrer, ledgersvc.UserCommissionAvailable); !bal.Equal(dec2("5.00")) {
		t.Fatalf("只该扣一次，可提现佣金科目 %s", bal)
	}
	var posts int
	if err := e.row(ctx, `SELECT count(*) FROM ledger_transactions WHERE kind = 'commission_paid' AND source_id = ?`, id).Scan(&posts); err != nil || posts != 1 {
		t.Fatalf("打款交易 %d 笔 err=%v", posts, err)
	}
}

// 分两步时批准的人留着：先批准、后由另一个管理员打款，审核人不被打款人盖掉。
func TestPayApprovedKeepsReviewer(t *testing.T) {
	e, ctx := newEnv(t)
	first, second := newUser(t, e, ctx), newUser(t, e, ctx)
	setConfig(t, e, ctx, first, 10, 0, "10.00", "every_order")
	referrer, buyer := newUser(t, e, ctx), newUser(t, e, ctx)
	accrueAvailable(t, e, ctx, referrer, buyer, "200.00")
	id, err := e.svc.RequestWithdrawal(userCtx(ctx, referrer), referrer, dec2("15.00"), "alipay", "alipay a@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ReviewWithdrawal(adminCtx(ctx, first), id, true, ""); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.MarkWithdrawalPaid(adminCtx(ctx, second), id, "TX-1", nil); err != nil {
		t.Fatal(err)
	}
	var reviewer, payer uuid.UUID
	if err := e.row(ctx, `SELECT reviewed_by, paid_by FROM withdrawals WHERE id = ?`, id).Scan(&reviewer, &payer); err != nil {
		t.Fatal(err)
	}
	if reviewer != first || payer != second {
		t.Fatalf("审核人 %s 打款人 %s，应为 %s / %s", reviewer, payer, first, second)
	}
}

func TestRejectWithdrawal(t *testing.T) {
	e, ctx := newEnv(t)
	admin := newUser(t, e, ctx)
	setConfig(t, e, ctx, admin, 10, 0, "10.00", "every_order")
	referrer, buyer := newUser(t, e, ctx), newUser(t, e, ctx)
	accrueAvailable(t, e, ctx, referrer, buyer, "200.00")
	uctx, actx := userCtx(ctx, referrer), adminCtx(ctx, admin)
	id, err := e.svc.RequestWithdrawal(uctx, referrer, dec2("15.00"), "alipay", "alipay a@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ReviewWithdrawal(actx, id, false, "  "); errCode(err) != errs.ValidationFailed {
		t.Fatalf("拒绝不给理由应 422: %v", err)
	}
	st, err := e.svc.ReviewWithdrawal(actx, id, false, "收款信息不全")
	if err != nil || st != WithdrawalRejected {
		t.Fatalf("拒绝: %s %v", st, err)
	}
	if err := e.svc.MarkWithdrawalPaid(actx, id, "TX-0001", nil); !errors.Is(err, ErrWithdrawalNotPayable) {
		t.Fatalf("已驳回的打款应拒绝: %v", err)
	}
	if _, err := e.svc.ReviewWithdrawal(actx, id, true, ""); !errors.Is(err, ErrWithdrawalHandled) {
		t.Fatalf("已驳回的再批准应拒绝: %v", err)
	}

	mc, err := e.svc.MyCommission(ctx, referrer)
	if err != nil {
		t.Fatal(err)
	}
	if !mc.Summary.Available.Equal(dec2("20.00")) || !mc.Summary.Withdrawing.IsZero() {
		t.Fatalf("拒绝后应全额退回可提现: %s / %s", mc.Summary.Available, mc.Summary.Withdrawing)
	}
	if len(mc.Withdrawals) != 1 || mc.Withdrawals[0].RejectReason != "收款信息不全" {
		t.Fatalf("提现记录 %+v", mc.Withdrawals)
	}
	if bal := accountBalance(t, e, ctx, referrer, ledgersvc.UserCommissionAvailable); !bal.Equal(dec2("20.00")) {
		t.Fatalf("拒绝不动账，可提现佣金科目 %s", bal)
	}
	// 拒绝后可以重新申请全额
	if _, err := e.svc.RequestWithdrawal(uctx, referrer, dec2("20.00"), "alipay", "alipay a@example.test"); err != nil {
		t.Fatalf("拒绝后重新申请: %v", err)
	}
}

// 预填只取自己最近一次申请的账号：没提过、别人提过、那次被驳回、密文解不开，都不给
func TestLastPayout(t *testing.T) {
	e, ctx := newEnv(t)
	admin := newUser(t, e, ctx)
	setConfig(t, e, ctx, admin, 10, 0, "10.00", "every_order")
	mine, other, buyer := newUser(t, e, ctx), newUser(t, e, ctx), newUser(t, e, ctx)
	accrueAvailable(t, e, ctx, mine, buyer, "900.00")
	otherBuyer := newUser(t, e, ctx)
	accrueAvailable(t, e, ctx, other, otherBuyer, "900.00")
	actx := adminCtx(ctx, admin)

	want := func(step string, user uuid.UUID, method, detail string) {
		t.Helper()
		got, err := e.svc.LastPayout(userCtx(ctx, user), user)
		if err != nil || got != (LastPayout{Method: method, Detail: detail}) {
			t.Fatalf("%s: %+v err=%v", step, got, err)
		}
	}
	apply := func(user uuid.UUID, detail string) uuid.UUID {
		t.Helper()
		id, err := e.svc.RequestWithdrawal(userCtx(ctx, user), user, dec2("15.00"), "alipay", detail)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	pay := func(id uuid.UUID) {
		t.Helper()
		if _, err := e.svc.ReviewWithdrawal(actx, id, true, ""); err != nil {
			t.Fatal(err)
		}
		if err := e.svc.MarkWithdrawalPaid(actx, id, "TX-"+id.String(), nil); err != nil {
			t.Fatal(err)
		}
	}

	want("没提过", mine, "", "")
	pay(apply(mine, " first@example.test "))
	want("提过一次", mine, "alipay", "first@example.test")
	want("别人提过不算", other, "", "")
	apply(other, "other@example.test")
	want("别人后提也不串", mine, "alipay", "first@example.test")
	want("各看各的", other, "alipay", "other@example.test")

	second := apply(mine, "second@example.test")
	want("改过账号取最近的", mine, "alipay", "second@example.test")
	if _, err := e.svc.ReviewWithdrawal(actx, second, false, "账号不对"); err != nil {
		t.Fatal(err)
	}
	want("最近一次被驳回，不退回去用更早的", mine, "", "")

	// 把别人的密文挪过来（或清除用户时抹成一个字节）解不开：按没有算，不报错
	third := apply(mine, "third@example.test")
	if err := e.exec(ctx, `UPDATE withdrawals SET payout_sealed = (SELECT payout_sealed FROM withdrawals WHERE user_id = ?) WHERE id = ?`, other, third); err != nil {
		t.Fatal(err)
	}
	want("别人的密文解不开", mine, "", "")
}

func TestAdminWithdrawalsAndOverview(t *testing.T) {
	e, ctx := newEnv(t)
	admin := newUser(t, e, ctx)
	setConfig(t, e, ctx, admin, 10, 0, "10.00", "every_order")
	before, err := e.svc.AdminOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	referrer, buyer := newUser(t, e, ctx), newUser(t, e, ctx)
	accrueAvailable(t, e, ctx, referrer, buyer, "200.00")
	id, err := e.svc.RequestWithdrawal(userCtx(ctx, referrer), referrer, dec2("15.00"), "alipay", "alipay a@example.test")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.AdminWithdrawals(ctx, []string{"bogus"}); errCode(err) != errs.ValidationFailed {
		t.Fatalf("非法状态应 422: %v", err)
	}
	if _, err := e.svc.AdminWithdrawals(ctx, []string{WithdrawalRequested, "bogus"}); errCode(err) != errs.ValidationFailed {
		t.Fatalf("混进一个非法状态也应 422: %v", err)
	}
	// 「已完成」= paid,rejected：刚申请的不在里面
	done, err := e.svc.AdminWithdrawals(ctx, []string{WithdrawalPaid, WithdrawalRejected})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range done {
		if r.ID == id || (r.Status != WithdrawalPaid && r.Status != WithdrawalRejected) {
			t.Fatalf("已完成筛出了 %s", r.Status)
		}
	}
	// 「处理中」= requested,approved（重复的状态去重）
	rows, err := e.svc.AdminWithdrawals(ctx, []string{WithdrawalRequested, WithdrawalApproved, WithdrawalRequested})
	if err != nil {
		t.Fatal(err)
	}
	var got *AdminWithdrawal
	for i := range rows {
		if rows[i].Status != WithdrawalRequested && rows[i].Status != WithdrawalApproved {
			t.Fatalf("按状态筛出了 %s", rows[i].Status)
		}
		if rows[i].ID == id {
			got = &rows[i]
		}
	}
	if got == nil {
		t.Fatal("列表里没有刚申请的提现")
	}
	if got.PayoutDetail != "alipay a@example.test" || got.UserID != referrer || got.Email == "" ||
		!got.Amount.Equal(dec2("15.00")) || !got.EarnedTotal.Equal(dec2("20.00")) || got.CompletedAt != nil {
		t.Fatalf("列表行不对: %+v", *got)
	}

	after, err := e.svc.AdminOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !after.TotalEarned.Sub(before.TotalEarned).Equal(dec2("20.00")) ||
		!after.Available.Sub(before.Available).Equal(dec2("20.00")) ||
		!after.ThisMonth.Sub(before.ThisMonth).Equal(dec2("20.00")) ||
		after.Entries-before.Entries != 1 ||
		after.WaitingWithdrawals-before.WaitingWithdrawals != 1 ||
		after.InvitedUsers-before.InvitedUsers != 1 {
		t.Fatalf("概览增量不对: before=%+v after=%+v", before, after)
	}
	if after.RatePercent != 10 || after.FreezeDays != 0 || !after.MinWithdraw.Equal(dec2("10.00")) || after.Scope != "every_order" {
		t.Fatalf("概览参数 %+v", after)
	}
}

func TestMyCommissionSummary(t *testing.T) {
	e, ctx := newEnv(t)
	admin := newUser(t, e, ctx)
	setConfig(t, e, ctx, admin, 10, 0, "10.00", "every_order")
	referrer, b1, b2 := newUser(t, e, ctx), newUser(t, e, ctx), newUser(t, e, ctx)
	accrueAvailable(t, e, ctx, referrer, b1, "200.00") // 20.00 已解冻

	setConfig(t, e, ctx, admin, 10, 3, "10.00", "every_order")
	refer(e, b2, referrer)
	if err := e.svc.OnOrderPaid(ctx, newPaidOrder(t, e, ctx, b2, "50.00")); err != nil { // 5.00 冻结中
		t.Fatal(err)
	}
	uctx := userCtx(ctx, referrer)
	if _, err := e.svc.TransferToBalance(uctx, referrer, dec2("3.00")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RequestWithdrawal(uctx, referrer, dec2("10.00"), "alipay", "alipay a@example.test"); err != nil {
		t.Fatal(err)
	}

	mc, err := e.svc.MyCommission(ctx, referrer)
	if err != nil {
		t.Fatal(err)
	}
	s := mc.Summary
	if !s.Pending.Equal(dec2("5.00")) || !s.Available.Equal(dec2("7.00")) ||
		!s.Withdrawing.Equal(dec2("10.00")) || !s.Settled.IsZero() || !s.TotalEarned.Equal(dec2("25.00")) {
		t.Fatalf("金额汇总 %+v", s)
	}
	if s.Invitees != 2 || s.Orders != 2 || s.PaidInvitees != 2 || s.RatePercent != 10 ||
		!s.MinWithdraw.Equal(dec2("10.00")) || s.Scope != "every_order" {
		t.Fatalf("计数与参数 %+v", s)
	}
	if len(mc.Entries) != 2 || len(mc.Withdrawals) != 1 || len(mc.Transfers) != 1 {
		t.Fatalf("明细条数 entries=%d withdrawals=%d transfers=%d", len(mc.Entries), len(mc.Withdrawals), len(mc.Transfers))
	}
	for _, en := range mc.Entries {
		if len(en.From) < 5 || en.From[:5] != "cm***" || en.OrderNo == "" || en.RateBP != 1000 {
			t.Fatalf("佣金明细 %+v", en)
		}
	}

	// 没有任何记录的用户：列表是空切片不是 nil
	lone := newUser(t, e, ctx)
	mc, err = e.svc.MyCommission(ctx, lone)
	if err != nil {
		t.Fatal(err)
	}
	if mc.Entries == nil || mc.Withdrawals == nil || mc.Transfers == nil || !mc.Summary.Available.IsZero() {
		t.Fatalf("空用户 %+v", mc)
	}
}
