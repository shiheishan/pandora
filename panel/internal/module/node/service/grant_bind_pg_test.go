package service

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// codeOf 取对外错误码；不是 *errs.Error 回空串。
func codeOf(err error) errs.Code {
	if e := errs.As(err); e != nil {
		return e.Code
	}
	return ""
}

// TestNodeGrantBindPG：独立节点只放进一份订阅——线路与名单只有那一份有它，同一用户的另一份没有；
// 用户改放后跟着换；放别人的、放一次性的被拒；放的那份不能用了显示暂停，不自动换。
func TestNodeGrantBindPG(t *testing.T) {
	e, ctx := newDeliveryEnv(t)
	p1 := e.dPool(t, ctx, PoolActive)
	srv := e.dServer(t, ctx, "ready", ptrDur(time.Minute))
	_ = e.dNode(t, ctx, &p1, srv, "active", 22001, "plan-node")
	nOwn := e.dNode(t, ctx, nil, srv, "active", 22002, "own-node") // 不在任何池：授权也要进名单
	v := e.dVersion(t, ctx, nil, nil, p1)

	u := e.dUser(t, ctx, "active", nil)
	sub1 := e.dSub(t, ctx, u, v, subOpts{})
	sub2 := e.dSub(t, ctx, u, v, subOpts{})
	other := e.dUser(t, ctx, "active", nil)
	subOther := e.dSub(t, ctx, other, v, subOpts{})
	e.svc.devUsers = grantEmails{u: "u@example.test", other: "o@example.test"}
	plan := uuid.New()
	once := liveSum(uuid.New(), plan, 10)
	once.PlanKind = catalogsvc.KindOneTime
	subs := fakeShopSubs{
		// sub1 到期最晚：没指定时缺省放它
		u:     {liveSum(sub2.ID, plan, 10), liveSum(sub1.ID, plan, 40), once},
		other: {liveSum(subOther.ID, plan, 30)},
	}
	e.svc.shopSubs = subs

	has := func(sub fixtureSub) bool {
		t.Helper()
		nodes, err := e.svc.DeliverableNodes(ctx, subsvc.NodeQuery{SubscriptionID: sub.ID, UserID: u, PlanVersionID: v})
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(lineNames(nodes), "own-node")
	}
	inRoster := func(sub fixtureSub) bool {
		t.Helper()
		rs, err := e.svc.Rosters(ctx, []uuid.UUID{srv})
		if err != nil {
			t.Fatal(err)
		}
		r, ok := rosterOf(rs, srv, nOwn)
		if !ok {
			return false
		}
		_, in := hasUID(r, sub.UID)
		return in
	}

	g, err := e.svc.CreateGrant(ctx, GrantInput{NodeID: nOwn, UserID: u})
	if err != nil {
		t.Fatal(err)
	}
	if g.SubscriptionID == nil || *g.SubscriptionID != sub1.ID {
		t.Fatalf("缺省应放到期最晚的那份，得 %v", g.SubscriptionID)
	}
	if !has(sub1) || has(sub2) {
		t.Fatal("线路：只有 sub1 有 own-node")
	}
	if !inRoster(sub1) || inRoster(sub2) {
		t.Fatal("名单：只有 sub1 的凭据能连 own-node")
	}

	// 我的独立节点：在用，能改放到 sub2（一次性的不在可选里）
	mine, err := e.svc.MyGrants(ctx, u)
	if err != nil || len(mine) != 1 {
		t.Fatalf("我的独立节点 %+v %v", mine, err)
	}
	if mine[0].State != MyGrantActive || !mine[0].CanRebind || !slices.Equal(mine[0].BindTargets, []uuid.UUID{sub2.ID}) {
		t.Fatalf("在用、可改放到 sub2：%+v", mine[0])
	}

	// 改放：别人的、一次性的、不存在的都被拒；别人改不了我的
	for _, bad := range []uuid.UUID{subOther.ID, once.ID, uuid.New()} {
		if err := e.svc.BindMyGrant(ctx, u, g.ID, bad); codeOf(err) != errs.ValidationFailed {
			t.Fatalf("放到 %v 应 422，得 %v", bad, err)
		}
	}
	if err := e.svc.BindMyGrant(ctx, other, g.ID, subOther.ID); codeOf(err) != errs.NotFound {
		t.Fatalf("别人的授权应 404，得 %v", err)
	}
	if err := e.svc.BindMyGrant(ctx, u, g.ID, sub2.ID); err != nil {
		t.Fatal(err)
	}
	if has(sub1) || !has(sub2) || inRoster(sub1) || !inRoster(sub2) {
		t.Fatal("改放后应只在 sub2")
	}
	// 再放一次同一份：不报错
	if err := e.svc.BindMyGrant(ctx, u, g.ID, sub2.ID); err != nil {
		t.Fatalf("重复改放到同一份 %v", err)
	}

	// sub2 到期：显示暂停，不自动换到 sub1
	ended := liveSum(sub2.ID, plan, -1)
	ended.State = subsvc.StateEnded
	subs[u] = []subsvc.Summary{ended, liveSum(sub1.ID, plan, 40)}
	mine, _ = e.svc.MyGrants(ctx, u)
	if mine[0].State != MyGrantPaused || mine[0].SubscriptionID == nil || *mine[0].SubscriptionID != sub2.ID {
		t.Fatalf("放的那份停用后应暂停且不换：%+v", mine[0])
	}

	// 后台改放：别人的那份被拒
	if _, err := e.svc.UpdateGrant(ctx, g.ID, GrantPatch{SubscriptionID: &subOther.ID}); codeOf(err) != errs.ValidationFailed {
		t.Fatalf("后台放到别人的那份应 422，得 %v", err)
	}
	if out, err := e.svc.UpdateGrant(ctx, g.ID, GrantPatch{SubscriptionID: &sub1.ID}); err != nil || out.SubscriptionID == nil || *out.SubscriptionID != sub1.ID {
		t.Fatalf("后台改放 %+v %v", out, err)
	}
	if out, err := e.svc.UpdateGrant(ctx, g.ID, GrantPatch{SubscriptionID: &sub1.ID}); err != nil || *out.SubscriptionID != sub1.ID {
		t.Fatalf("后台放到已在的那份应原样返回 %+v %v", out, err)
	}

	// 到期的授权不能改放
	e.mustExec(t, ctx, `UPDATE node_grants SET expires_at = now() - interval '1 minute' WHERE id = ?`, g.ID)
	if err := e.svc.BindMyGrant(ctx, u, g.ID, sub1.ID); codeOf(err) != errs.Conflict {
		t.Fatalf("到期的授权改放应 409，得 %v", err)
	}
}

// TestBindable：能放的那份要生效中、订阅套餐、套餐在节点挂过的商品所属套餐里（没商品或有旧商品不限）。
func TestBindable(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	live := liveSum(uuid.New(), a, 10)
	once := live
	once.PlanKind = catalogsvc.KindOneTime
	ended := live
	ended.State = subsvc.StateEnded
	plans := map[uuid.UUID]bool{a: true}
	cases := []struct {
		name string
		sum  subsvc.Summary
		pl   map[uuid.UUID]bool
		open bool
		want bool
	}{
		{"同套餐", live, plans, false, true},
		{"跨套餐", live, map[uuid.UUID]bool{b: true}, false, false},
		{"不限套餐", live, nil, true, true},
		{"一次性", once, plans, false, false},
		{"一次性且不限", once, nil, true, false},
		{"已停用", ended, plans, false, false},
	}
	for _, c := range cases {
		if got := bindable(c.sum, c.pl, c.open); got != c.want {
			t.Errorf("%s: 得 %v 期望 %v", c.name, got, c.want)
		}
	}
}
