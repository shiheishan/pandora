package service

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// fakeOffers 同时实现 OfferGate 与 BuyerReader：按用户给开关值和购买情况，并数 Buyer 被读了几次。
type fakeOffers struct {
	on     map[uuid.UUID]bool
	buyers map[uuid.UUID]Buyer
	reads  int
}

func (f *fakeOffers) OffersEnabled(_ context.Context, userID uuid.UUID) bool {
	return f.on[userID]
}

func (f *fakeOffers) Buyer(_ context.Context, userID uuid.UUID) (Buyer, error) {
	f.reads++
	return f.buyers[userID], nil
}

func useOffers(e *env) *fakeOffers {
	f := &fakeOffers{on: map[uuid.UUID]bool{}, buyers: map[uuid.UUID]Buyer{}}
	e.svc.UseOfferGate(f)
	e.svc.UseBuyers(f)
	return f
}

// shownCoupon 建一张券并设展示对象，返回券码。
func shownCoupon(t *testing.T, e *env, actx context.Context, prefix string, spec Spec, audience ...string) string {
	t.Helper()
	code := randCode(prefix)
	id, _, err := e.svc.CreateCoupon(actx, code, spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.SetDisplay(actx, id, audience); err != nil {
		t.Fatal(err)
	}
	return code
}

func offerCodes(t *testing.T, e *env, ctx context.Context, user uuid.UUID) []string {
	t.Helper()
	offers, err := e.svc.Offers(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	if offers == nil {
		t.Fatal("Offers 返回了 nil，应是空切片")
	}
	codes := make([]string, len(offers))
	for i, o := range offers {
		codes[i] = o.Code
	}
	return codes
}

func TestOffersOnlyUsableDisplayedCouponsPG(t *testing.T) {
	e := newEnv(t)
	f := useOffers(e)
	ctx := e.txCtx()
	admin := newUser(t, e, ctx)
	actx := adminCtx(ctx, admin)
	now := time.Now()
	in3d, in9d := now.Add(72*time.Hour), now.Add(216*time.Hour)
	past, tomorrow := now.Add(-time.Hour), now.Add(24*time.Hour)

	// 元旦券：满 25 打 8 折、3 天后到期、限一个套餐，给新客、已过期、月付在用
	plan := newPlan(t, e, ctx)
	ny := percentSpec(2000)
	ny.MinOrder = decimal.RequireFromString("25")
	ny.ValidUntil = &in3d
	ny.PlanIDs = []uuid.UUID{plan}
	nyCode := shownCoupon(t, e, actx, "NY", ny, AudienceNew, AudienceLapsed, AudienceMonthly)
	// 老客券：立减 5 元、不限期，只给其他在用
	otherCode := shownCoupon(t, e, actx, "OLD", fixedSpec("5.00"), AudienceOther)
	// 下面几张都勾了新客，但各有一条让它不该出现
	hidden := percentSpec(1000)
	if _, _, err := e.svc.CreateCoupon(actx, randCode("HID"), hidden); err != nil { // 没勾展示
		t.Fatal(err)
	}
	expired := percentSpec(1000)
	expired.ValidUntil = &past
	shownCoupon(t, e, actx, "EXP", expired, AudienceNew)
	future := percentSpec(1000)
	future.ValidFrom = &tomorrow
	shownCoupon(t, e, actx, "FUT", future, AudienceNew)
	pausedCode := shownCoupon(t, e, actx, "PAU", percentSpec(1000), AudienceNew)
	execSQL(t, e, ctx, `UPDATE coupons SET status = 'paused' WHERE code = ?`, pausedCode)
	one := 1
	usedUp := fixedSpec("1.00")
	usedUp.MaxRedemptions = &one
	usedUpCode := shownCoupon(t, e, actx, "ONE", usedUp, AudienceNew)
	someone := newUser(t, e, ctx)
	if _, err := e.svc.Reserve(ctx, usedUpCode, target(someone, "10.00"), newOrder(t, e, ctx, someone)); err != nil {
		t.Fatal(err)
	}
	// 用户组券：9 天后到期，只有组里的人看得到
	group := newGroup(t, e, ctx)
	grouped := fixedSpec("3.00")
	grouped.UserGroupID = &group
	grouped.ValidUntil = &in9d
	groupCode := shownCoupon(t, e, actx, "GRP", grouped, AudienceNew)

	fresh := newUser(t, e, ctx)

	// 开关对这个账号关着：空列表，而且不去读购买情况
	if got := offerCodes(t, e, ctx, fresh); len(got) != 0 || f.reads != 0 {
		t.Fatalf("开关关着时得到 %v、读了 %d 次购买情况，期望空、0 次", got, f.reads)
	}

	f.on[fresh] = true
	// 新客：只有元旦券（过期、没开始、停用、用完、不在组里、没勾展示的都不出现）
	offers, err := e.svc.Offers(ctx, fresh)
	if err != nil {
		t.Fatal(err)
	}
	if len(offers) != 1 || offers[0].Code != nyCode {
		t.Fatalf("新客看到 %+v，期望只有 %s", offers, nyCode)
	}
	o := offers[0]
	if o.Face.Kind != KindPercent || o.Face.PercentBP != 2000 || !o.MinOrder.Equal(decimal.RequireFromString("25")) ||
		o.MaxDiscount != nil || o.ValidUntil == nil || !o.ValidUntil.Equal(in3d.Truncate(time.Microsecond)) ||
		!slices.Equal(o.PlanIDs, []uuid.UUID{plan}) {
		t.Fatalf("券面 %+v，期望 8 折、满 25、3 天后到期、限一个套餐", o)
	}

	// 进了用户组：多一张组券，快到期的元旦券在前
	e.users.groups[fresh] = group
	if got := offerCodes(t, e, ctx, fresh); !slices.Equal(got, []string{nyCode, groupCode}) {
		t.Fatalf("组内新客看到 %v，期望 [%s %s]", got, nyCode, groupCode)
	}
	delete(e.users.groups, fresh)

	// 月付 10 元：元旦券。月付正好 25 元：对满 25 的元旦券算「其他在用」；老客券没有门槛，对它仍算「月付在用」，两张都不该看到
	f.buyers[fresh] = Buyer{Paid: true, Live: []LiveSub{{Monthly: true, Amount: decimal.RequireFromString("10")}}}
	if got := offerCodes(t, e, ctx, fresh); !slices.Equal(got, []string{nyCode}) {
		t.Fatalf("月付 10 元看到 %v，期望 [%s]", got, nyCode)
	}
	f.buyers[fresh] = Buyer{Paid: true, Live: []LiveSub{{Monthly: true, Amount: decimal.RequireFromString("25")}}}
	if got := offerCodes(t, e, ctx, fresh); len(got) != 0 {
		t.Fatalf("月付 25 元看到 %v，期望什么都没有", got)
	}
	// 季付 9 元：不是月付，对哪张券都算「其他在用」，只看到老客券
	f.buyers[fresh] = Buyer{Paid: true, Live: []LiveSub{{Monthly: false, Amount: decimal.RequireFromString("9")}}}
	if got := offerCodes(t, e, ctx, fresh); !slices.Equal(got, []string{otherCode}) {
		t.Fatalf("季付 9 元看到 %v，期望 [%s]", got, otherCode)
	}

	// 已过期用户用掉了元旦券（每人 1 次）：不再出现
	f.buyers[fresh] = Buyer{Paid: true}
	if got := offerCodes(t, e, ctx, fresh); !slices.Equal(got, []string{nyCode}) {
		t.Fatalf("已过期用户看到 %v，期望 [%s]", got, nyCode)
	}
	tg := target(fresh, "30.00")
	tg.PlanID = &plan
	if _, err := e.svc.Reserve(ctx, nyCode, tg, newOrder(t, e, ctx, fresh)); err != nil {
		t.Fatal(err)
	}
	if got := offerCodes(t, e, ctx, fresh); len(got) != 0 {
		t.Fatalf("用过之后还看到 %v", got)
	}
}

func TestOffersCappedPG(t *testing.T) {
	e := newEnv(t)
	f := useOffers(e)
	ctx := e.txCtx()
	actx := adminCtx(ctx, newUser(t, e, ctx))
	for range OffersMax + 2 {
		shownCoupon(t, e, actx, "CAP", percentSpec(500), AudienceNew)
	}
	u := newUser(t, e, ctx)
	f.on[u] = true
	if got := offerCodes(t, e, ctx, u); len(got) != OffersMax {
		t.Fatalf("得到 %d 张，期望上限 %d", len(got), OffersMax)
	}
}

func TestSetDisplayPG(t *testing.T) {
	e := newEnv(t)
	ctx := e.txCtx()
	actx := adminCtx(ctx, newUser(t, e, ctx))
	code := randCode("DSP")
	id, _, err := e.svc.CreateCoupon(actx, code, percentSpec(1000))
	if err != nil {
		t.Fatal(err)
	}
	display := func() []string {
		t.Helper()
		rows, _, err := e.svc.ListCoupons(ctx, ListFilter{Query: code}, 10, 0)
		if err != nil || len(rows) != 1 {
			t.Fatalf("列表 %d 行 err=%v", len(rows), err)
		}
		return rows[0].Display
	}
	audits := func() int {
		t.Helper()
		var n int
		if err := e.row(ctx, `SELECT count(*) FROM audit_events WHERE action = ? AND resource_id = ?`, ActionDisplayChange, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if got := display(); got == nil || len(got) != 0 {
		t.Fatalf("新建的券展示对象 %v，期望空切片", got)
	}
	err = e.svc.SetDisplay(actx, id, []string{AudienceNew, "vip"})
	if errCode(err) != errs.ValidationFailed || errs.As(err).Fields["audience"] == "" {
		t.Fatalf("不认识的对象：%v，期望 422 fields.audience", err)
	}
	if audits() != 0 {
		t.Fatal("校验失败也写了审计")
	}

	// 顺序按固定的 new、lapsed、monthly、other，不按请求里的先后；重复的不算两次
	if err := e.svc.SetDisplay(actx, id, []string{AudienceMonthly, AudienceNew, AudienceMonthly}); err != nil {
		t.Fatal(err)
	}
	if got := display(); !slices.Equal(got, []string{AudienceNew, AudienceMonthly}) {
		t.Fatalf("展示对象 %v", got)
	}
	var before, after string
	if err := e.row(ctx, `SELECT data->>'before', data->>'after' FROM audit_events WHERE action = ? AND resource_id = ?`,
		ActionDisplayChange, id).Scan(&before, &after); err != nil || before != `[]` || after != `["new", "monthly"]` {
		t.Fatalf("审计 before=%s after=%s err=%v", before, after, err)
	}
	// 没变：不再写审计
	if err := e.svc.SetDisplay(actx, id, []string{AudienceNew, AudienceMonthly}); err != nil {
		t.Fatal(err)
	}
	if n := audits(); n != 1 {
		t.Fatalf("没变也写了审计，共 %d 条", n)
	}
	// 清空 = 不展示
	if err := e.svc.SetDisplay(actx, id, []string{}); err != nil {
		t.Fatal(err)
	}
	if got := display(); len(got) != 0 || audits() != 2 {
		t.Fatalf("清空后展示对象 %v、审计 %d 条", got, audits())
	}

	// 不存在的、已删除的券都当不存在
	if err := e.svc.SetDisplay(actx, uuid.New(), []string{AudienceNew}); errCode(err) != errs.NotFound {
		t.Fatalf("不存在的券：%v", err)
	}
	u := newUser(t, e, ctx)
	if _, err := e.svc.Reserve(ctx, code, target(u, "10.00"), newOrder(t, e, ctx, u)); err != nil {
		t.Fatal(err)
	}
	if mode, err := e.svc.DeleteCoupon(actx, id); err != nil || mode != DeleteSoft {
		t.Fatalf("软删 mode=%s err=%v", mode, err)
	}
	if err := e.svc.SetDisplay(actx, id, []string{AudienceNew}); errCode(err) != errs.NotFound {
		t.Fatalf("已删除的券：%v", err)
	}
}
