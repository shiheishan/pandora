package service

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
)

// grantEmails 是测试用的用户邮箱表，代替 identity。
type grantEmails map[uuid.UUID]string

func (g grantEmails) Emails(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		if v, ok := g[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

// fakeShopSubs 代替 subscription 的 ByUser：按用户给出他名下各份的摘要。
type fakeShopSubs map[uuid.UUID][]subsvc.Summary

func (f fakeShopSubs) ByUser(_ context.Context, userID uuid.UUID) (subsvc.UserSubscriptions, error) {
	return subsvc.UserSubscriptions{Subscriptions: f[userID]}, nil
}

// liveSum 是一份生效中的订阅套餐摘要（流量不限），到期在 days 天后。
func liveSum(id, planID uuid.UUID, days int) subsvc.Summary {
	s := subsvc.Summary{PlanKind: catalogsvc.KindSubscription, State: subsvc.StateLive}
	s.ID, s.PlanID, s.PeriodEnd = id, planID, time.Now().Add(time.Duration(days)*24*time.Hour)
	return s
}

// TestNodeGrantsPG：独立节点授权的整条链路——授权后线路与名单都并上该节点，收回、到期后立刻消失，
// 其他用户、没有生效订阅的用户都不受影响。
func TestNodeGrantsPG(t *testing.T) {
	e, ctx := newDeliveryEnv(t)
	p1 := e.dPool(t, ctx, PoolActive)
	srv := e.dServer(t, ctx, "ready", ptrDur(time.Minute))
	_ = e.dNode(t, ctx, &p1, srv, "active", 21001, "plan-node")
	nOwn := e.dNode(t, ctx, nil, srv, "active", 21002, "own-node")
	v := e.dVersion(t, ctx, nil, nil, p1)

	uA := e.dUser(t, ctx, "active", nil)
	subA := e.dSub(t, ctx, uA, v, subOpts{})
	uB := e.dUser(t, ctx, "active", nil)
	subB := e.dSub(t, ctx, uB, v, subOpts{})
	uC := e.dUser(t, ctx, "active", nil) // 没有订阅
	emails := grantEmails{uA: "a@example.test", uB: "b@example.test", uC: "c@example.test"}
	e.svc.devUsers = emails
	plan := uuid.New()
	e.svc.shopSubs = fakeShopSubs{uA: {liveSum(subA.ID, plan, 30)}, uB: {liveSum(subB.ID, plan, 30)}}

	lines := func(user uuid.UUID, sub fixtureSub) []string {
		nodes, err := e.svc.DeliverableNodes(ctx, subsvc.NodeQuery{SubscriptionID: sub.ID, UserID: user, PlanVersionID: v})
		if err != nil {
			t.Fatal(err)
		}
		n := lineNames(nodes)
		slices.Sort(n)
		return n
	}
	rosterHas := func(sub fixtureSub) bool {
		rs, err := e.svc.Rosters(ctx, []uuid.UUID{srv})
		if err != nil {
			t.Fatal(err)
		}
		r, ok := rosterOf(rs, srv, nOwn)
		if !ok {
			t.Fatal("名单里应有 own-node 这个节点")
		}
		_, has := hasUID(r, sub.UID)
		return has
	}

	if got := lines(uA, subA); !slices.Equal(got, []string{"plan-node"}) {
		t.Fatalf("授权前线路 %v", got)
	}
	if rosterHas(subA) {
		t.Fatal("授权前 A 不该在 own-node 名单里")
	}

	// 授权给 A
	g, err := e.svc.CreateGrant(ctx, GrantInput{NodeID: nOwn, UserID: uA, Note: " 测试 "})
	if err != nil {
		t.Fatal(err)
	}
	if !g.Effective || g.Status != GrantActive || g.Note != "测试" || g.UserEmail != "a@example.test" || g.Source != GrantSourceAdmin {
		t.Fatalf("授权结果 %+v", g)
	}
	if got := lines(uA, subA); !slices.Equal(got, []string{"own-node", "plan-node"}) {
		t.Fatalf("授权后 A 线路 %v", got)
	}
	// 独立节点排在普通节点最前（不排序的原始顺序）
	if raw, err := e.svc.DeliverableNodes(ctx, subsvc.NodeQuery{SubscriptionID: subA.ID, UserID: uA, PlanVersionID: v}); err != nil || len(raw) != 2 || raw[0].Name != "own-node" {
		t.Fatalf("独立节点应排最前: %v %v", lineNames(raw), err)
	}
	if got := lines(uB, subB); !slices.Equal(got, []string{"plan-node"}) {
		t.Fatalf("B 不该看到 own-node: %v", got)
	}
	if !rosterHas(subA) || rosterHas(subB) {
		t.Fatal("名单应只放行 A")
	}

	// 不限人数，B 也能拿
	gB, err := e.svc.CreateGrant(ctx, GrantInput{NodeID: nOwn, UserID: uB})
	if err != nil {
		t.Fatal(err)
	}
	if !rosterHas(subB) {
		t.Fatal("B 授权后应在名单里")
	}

	// 参数校验：过去的到期时间、不存在的用户、不存在的节点
	past := time.Now().Add(-time.Hour)
	if _, err := e.svc.CreateGrant(ctx, GrantInput{NodeID: nOwn, UserID: uC, ExpiresAt: &past}); err == nil {
		t.Fatal("过去的到期时间应被拒")
	}
	if _, err := e.svc.CreateGrant(ctx, GrantInput{NodeID: nOwn, UserID: uuid.New()}); err == nil {
		t.Fatal("不存在的用户应被拒")
	}
	if _, err := e.svc.CreateGrant(ctx, GrantInput{NodeID: uuid.New(), UserID: uC}); err == nil {
		t.Fatal("不存在的节点应被拒")
	}

	// 没有订阅的 C 授权成功，但名单、线路里都没有（订阅是前提）
	if _, err := e.svc.CreateGrant(ctx, GrantInput{NodeID: nOwn, UserID: uC}); err != nil {
		t.Fatal(err)
	}
	rs, _ := e.svc.Rosters(ctx, []uuid.UUID{srv})
	if r, _ := rosterOf(rs, srv, nOwn); len(r.Users) != 2 {
		t.Fatalf("名单应只有 A、B 两人，得 %d", len(r.Users))
	}

	// 列表
	byUser, err := e.svc.ListUserGrants(ctx, uA)
	if err != nil || len(byUser) != 1 || byUser[0].NodeName != "own-node" {
		t.Fatalf("按用户列 %+v %v", byUser, err)
	}
	byNode, err := e.svc.ListNodeGrants(ctx, nOwn)
	if err != nil || len(byNode) != 3 {
		t.Fatalf("按节点列 %+v %v", byNode, err)
	}
	if _, err := e.svc.ListNodeGrants(ctx, uuid.New()); err == nil {
		t.Fatal("不存在的节点应回 NotFound")
	}

	// 改到期时间：改成未来；改成过去被拒；清掉
	future := time.Now().Add(48 * time.Hour)
	if u, err := e.svc.UpdateGrant(ctx, g.ID, GrantPatch{ExpiresAt: &future}); err != nil || u.ExpiresAt == nil {
		t.Fatalf("改到期 %+v %v", u, err)
	}
	if _, err := e.svc.UpdateGrant(ctx, g.ID, GrantPatch{ExpiresAt: &past}); err == nil {
		t.Fatal("改成过去应被拒")
	}
	if u, err := e.svc.UpdateGrant(ctx, g.ID, GrantPatch{ClearExpiry: true}); err != nil || u.ExpiresAt != nil {
		t.Fatalf("清到期 %+v %v", u, err)
	}

	// 收回 A：立刻从线路和名单消失；再收回回冲突；收回后不能改
	if err := e.svc.RevokeGrant(ctx, g.ID); err != nil {
		t.Fatal(err)
	}
	if got := lines(uA, subA); !slices.Equal(got, []string{"plan-node"}) {
		t.Fatalf("收回后 A 线路 %v", got)
	}
	if rosterHas(subA) || !rosterHas(subB) {
		t.Fatal("收回只影响 A")
	}
	if err := e.svc.RevokeGrant(ctx, g.ID); err == nil {
		t.Fatal("重复收回应冲突")
	}
	if _, err := e.svc.UpdateGrant(ctx, g.ID, GrantPatch{ClearExpiry: true}); err == nil {
		t.Fatal("已收回的授权不能改")
	}
	// 收回后可以重新授权（唯一约束只管有效的）
	if _, err := e.svc.CreateGrant(ctx, GrantInput{NodeID: nOwn, UserID: uA}); err != nil {
		t.Fatalf("收回后重新授权: %v", err)
	}

	// 到期：把 B 的授权改成已过期但状态仍是 active，线路与名单立刻不放行；周期任务再把它翻成 expired
	e.mustExec(t, ctx, `UPDATE node_grants SET expires_at = now() - interval '1 minute' WHERE id = ?`, gB.ID)
	if got := lines(uB, subB); !slices.Equal(got, []string{"plan-node"}) {
		t.Fatalf("到期后 B 线路 %v", got)
	}
	if rosterHas(subB) {
		t.Fatal("到期后 B 不该在名单里")
	}
	n, err := e.svc.ExpireGrants(ctx)
	if err != nil || n != 1 {
		t.Fatalf("到期任务翻了 %d 条: %v", n, err)
	}
	if n, _ := e.svc.ExpireGrants(ctx); n != 0 {
		t.Fatalf("再跑应无事可做，得 %d", n)
	}
	list, _ := e.svc.ListUserGrants(ctx, uB)
	if len(list) != 1 || list[0].Status != GrantExpired || list[0].Effective {
		t.Fatalf("到期后状态 %+v", list)
	}

	// 同一用户同一节点已有有效授权时不能重复授权（放最后：唯一约束冲突会让测试用的外层事务中止）
	if _, err := e.svc.CreateGrant(ctx, GrantInput{NodeID: nOwn, UserID: uA}); err == nil {
		t.Fatal("重复授权应失败")
	}
}
