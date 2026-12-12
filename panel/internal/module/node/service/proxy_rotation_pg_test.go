package service

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 按服务器换代理身份：此刻名单上的、过期的、流量用完的、在这台节点上有过（已收回）授权的、管理员的都换；
// 只能用别的服务器的不动；dry_run 只统计不改；换完名单里下发的就是新值（旧值不再出现在任何名单里）。
func TestRotateServerProxyIdentitiesPG(t *testing.T) {
	e, ctx := newDeliveryEnv(t)
	pHit := e.dPool(t, ctx, PoolActive)
	pOther := e.dPool(t, ctx, PoolActive)
	sHit := e.dServer(t, ctx, "ready", ptrDur(time.Minute))
	sOther := e.dServer(t, ctx, "ready", ptrDur(time.Minute))
	nHit := e.dNode(t, ctx, &pHit, sHit, "active", 21001, "hit")
	nOther := e.dNode(t, ctx, &pOther, sOther, "active", 21002, "other")

	vBoth := e.dVersion(t, ctx, nil, nil, pHit, pOther)
	vOther := e.dVersion(t, ctx, nil, nil, pOther)

	// 用户 1 两份订阅都能用被入侵的服务器（此刻在名单上）；用户 2 只能用别的服务器（不动）；
	// 用户 3 的订阅已过期、用户 4 的流量用完（都不在名单，要换）；用户 5 只能用别的服务器，
	// 但在被入侵的节点上有过一条已收回的授权（要换）；用户 6 是管理员，订阅已过期、套餐也不含被入侵的池（管理员续上后进每个池，要换）
	u1 := e.dUser(t, ctx, "active", nil)
	a1 := e.dSub(t, ctx, u1, vBoth, subOpts{})
	a2 := e.dSub(t, ctx, u1, vBoth, subOpts{})
	u2 := e.dUser(t, ctx, "active", nil)
	b := e.dSub(t, ctx, u2, vOther, subOpts{})
	u3 := e.dUser(t, ctx, "active", nil)
	c := e.dSub(t, ctx, u3, vBoth, subOpts{Expired: true, PastEnd: true})
	gib := int64(1) << 30
	u4 := e.dUser(t, ctx, "active", nil)
	d := e.dSub(t, ctx, u4, vBoth, subOpts{QuotaLimit: &gib, QuotaConsumed: gib})
	u5 := e.dUser(t, ctx, "active", nil)
	g := e.dSub(t, ctx, u5, vOther, subOpts{})
	e.mustExec(t, ctx, `INSERT INTO node_grants (node_id, user_id, subscription_id, source, status, revoked_at)
		VALUES (?, ?, ?, 'admin', 'revoked', now())`, nHit, u5, g.ID)
	u6 := e.dUser(t, ctx, "active", nil)
	e.admins.set(u6, true)
	adm := e.dSub(t, ctx, u6, vOther, subOpts{Expired: true, PastEnd: true})
	rotate := []fixtureSub{a1, a2, c, d, g, adm}

	proxyOf := func(id uuid.UUID) uuid.UUID {
		t.Helper()
		var p uuid.UUID
		if err := e.row(ctx, `SELECT proxy_uuid FROM subscriptions WHERE id = ?`, id).Scan(&p); err != nil {
			t.Fatal(err)
		}
		return p
	}

	_, err := e.svc.RotateServerProxyIdentities(ctx, []uuid.UUID{sHit, uuid.New()}, false, 0)
	_ = invWantCode(t, err, errs.NotFound)

	dry, err2 := e.svc.RotateServerProxyIdentities(ctx, []uuid.UUID{sHit}, true, 0)
	if err2 != nil {
		t.Fatal(err2)
	}
	// 名单上只有 a1、a2
	if dry != (ProxyRotation{Nodes: 1, Subscriptions: 6, Users: 5, OnRoster: 2}) {
		t.Fatalf("预览 %+v，期望 1 个节点、6 份订阅、5 个账号、其中 2 份在名单上", dry)
	}
	for _, x := range rotate {
		if proxyOf(x.ID) != x.Proxy {
			t.Fatal("dry_run 不该改 proxy_uuid")
		}
	}

	got, err := e.svc.RotateServerProxyIdentities(ctx, []uuid.UUID{sHit}, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got != (ProxyRotation{Nodes: 1, Subscriptions: 6, Users: 5, OnRoster: 2, Rotated: 6}) {
		t.Fatalf("结果 %+v", got)
	}
	fresh := map[uuid.UUID]bool{}
	for _, x := range rotate {
		p := proxyOf(x.ID)
		if p == x.Proxy || fresh[p] {
			t.Fatalf("订阅 %s 应换成独有的新值：%s→%s", x.ID, x.Proxy, p)
		}
		fresh[p] = true
	}
	newA1 := proxyOf(a1.ID)
	if proxyOf(b.ID) != b.Proxy {
		t.Fatal("只能用别的服务器的订阅不该换")
	}

	// 两台服务器的名单都下发新值，旧值不再出现
	rosters, err := e.svc.Rosters(ctx, []uuid.UUID{sHit, sOther})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []struct{ server, node uuid.UUID }{{sHit, nHit}, {sOther, nOther}} {
		r, ok := rosterOf(rosters, n.server, n.node)
		if !ok {
			t.Fatalf("节点 %s 没有名单", n.node)
		}
		for _, u := range r.Users {
			if u.UUID == a1.Proxy || u.UUID == a2.Proxy {
				t.Fatalf("节点 %s 的名单里还有旧值 %s", n.node, u.UUID)
			}
		}
		if u, ok := hasUID(r, a1.UID); !ok || u.UUID != newA1 {
			t.Fatalf("节点 %s 上 a1 的名单项 %+v，期望新值 %s", n.node, u, newA1)
		}
	}

	var audits int
	if err := e.row(ctx, `SELECT count(*) FROM audit_events WHERE action = 'server.proxy_identities.rotate' AND jsonb_exists(data->'server_ids', ?)`, sHit.String()).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("审计 %d 条，期望 1 条（dry_run 不写）", audits)
	}
}

// 带宽限期的按服务器换代理身份（0..72h）与涉事服务器立即排除（grace_excluded_server_ids）：
//   - grace_hours 超出 0..72 报 422；
//   - 对涉事服务器 sHit 执行 grace_hours=72 轮换后：sHit 的名单立即不含旧 UUID；
//     未受影响的健康服务器 sHealthy 的名单同时包含主 (node_uid, new_uuid) 与影子 (grace_node_uid, old_uuid)；
//   - 对 sHealthy 紧接着再做一次按服务器换身份时，SubscriptionsByNodeUIDs 能认出名单里的 grace_node_uid，OnRoster 不翻倍；
//   - grace_hours=0 再次轮换时立即结束在途宽限，全网服务器旧 UUID 全部消失。
func TestRotateServerProxyIdentitiesGraceAndServerExclusionPG(t *testing.T) {
	e, ctx := newDeliveryEnv(t)
	pool := e.dPool(t, ctx, PoolActive)
	sHit := e.dServer(t, ctx, "ready", ptrDur(time.Minute))
	sHealthy := e.dServer(t, ctx, "ready", ptrDur(time.Minute))
	nHit := e.dNode(t, ctx, &pool, sHit, "active", 21101, "hit-grace")
	nHealthy := e.dNode(t, ctx, &pool, sHealthy, "active", 21102, "healthy-grace")

	throttle, maxDevices := 50000, 3
	ver := e.dVersion(t, ctx, &throttle, &maxDevices, pool)
	u := e.dUser(t, ctx, "active", nil)
	sub := e.dSub(t, ctx, u, ver, subOpts{})
	oldUUID := sub.Proxy

	// 参数越界校验（上限 72，不能为负）
	for _, bad := range []int{-1, 73, 168} {
		_, err := e.svc.RotateServerProxyIdentities(ctx, []uuid.UUID{sHit}, false, bad)
		_ = invWantCode(t, err, errs.ValidationFailed)
	}

	// 对涉事机 sHit 发起 72 小时宽限轮换
	got, err := e.svc.RotateServerProxyIdentities(ctx, []uuid.UUID{sHit}, false, 72)
	if err != nil {
		t.Fatal(err)
	}
	if got != (ProxyRotation{Nodes: 1, Subscriptions: 1, Users: 1, OnRoster: 1, Rotated: 1, GraceHours: 72}) {
		t.Fatalf("72h 轮换结果 = %+v", got)
	}

	var newUUID uuid.UUID
	if err := e.row(ctx, `SELECT proxy_uuid FROM subscriptions WHERE id = ?`, sub.ID).Scan(&newUUID); err != nil {
		t.Fatal(err)
	}
	if newUUID == oldUUID {
		t.Fatal("proxy_uuid 未更新")
	}

	var graceUID int64
	var graceUUID uuid.UUID
	if err := e.row(ctx, `SELECT grace_node_uid, grace_proxy_uuid FROM subscription_proxy_graces WHERE subscription_id = ? AND ended_at IS NULL`, sub.ID).
		Scan(&graceUID, &graceUUID); err != nil {
		t.Fatalf("读宽限行: %v", err)
	}
	if graceUID <= 0 || graceUID == sub.UID || graceUUID != oldUUID {
		t.Fatalf("宽限行异常: graceUID=%d subUID=%d graceUUID=%s oldUUID=%s", graceUID, sub.UID, graceUUID, oldUUID)
	}

	rosters, err := e.svc.Rosters(ctx, []uuid.UUID{sHit, sHealthy})
	if err != nil {
		t.Fatal(err)
	}

	// 1) 涉事服务器 sHit：旧 UUID 立即不在名单里，只剩新 UUID
	rHit, ok := rosterOf(rosters, sHit, nHit)
	if !ok {
		t.Fatal("涉事节点无名单")
	}
	if _, hasOld := hasUID(rHit, graceUID); hasOld {
		t.Fatalf("涉事服务器名单不应下发宽限 graceUID=%d", graceUID)
	}
	for _, ru := range rHit.Users {
		if ru.UUID == oldUUID {
			t.Fatalf("涉事服务器名单仍残留旧 UUID %s", oldUUID)
		}
	}
	if mainEntry, ok := hasUID(rHit, sub.UID); !ok || mainEntry.UUID != newUUID {
		t.Fatalf("涉事服务器主名单项 = %+v，期望新 UUID %s", mainEntry, newUUID)
	}

	// 2) 未受影响的健康服务器 sHealthy：同时含主 (sub.UID, newUUID) 与宽限 (graceUID, oldUUID)，限速与设备数一致
	rHealthy, ok := rosterOf(rosters, sHealthy, nHealthy)
	if !ok {
		t.Fatal("健康节点无名单")
	}
	mainHealthy, okMain := hasUID(rHealthy, sub.UID)
	graceHealthy, okGrace := hasUID(rHealthy, graceUID)
	if !okMain || !okGrace || mainHealthy.UUID != newUUID || graceHealthy.UUID != oldUUID {
		t.Fatalf("健康服务器双凭据不完整: main=%+v(%v) grace=%+v(%v)", mainHealthy, okMain, graceHealthy, okGrace)
	}
	if mainHealthy.SpeedLimitKbps != graceHealthy.SpeedLimitKbps || mainHealthy.DeviceLimit != graceHealthy.DeviceLimit {
		t.Fatalf("宽限行限速/设备数与主行不一致: main=%+v grace=%+v", mainHealthy, graceHealthy)
	}

	// 3) 健康服务器此时名单含两条 UID（sub.UID + graceUID）：对它做预览时 OnRoster 仍精确为 1 份订阅（去重且识别 graceUID）
	dry2, err := e.svc.RotateServerProxyIdentities(ctx, []uuid.UUID{sHealthy}, true, 24)
	if err != nil {
		t.Fatal(err)
	}
	if dry2.Subscriptions != 1 || dry2.OnRoster != 1 {
		t.Fatalf("含宽限行时二次预览去重异常: %+v", dry2)
	}

	// 4) grace_hours=0 紧急废止：全网所有服务器（含 sHealthy）立即移除宽限行
	if _, err := e.svc.RotateServerProxyIdentities(ctx, []uuid.UUID{sHit}, false, 0); err != nil {
		t.Fatal(err)
	}
	rostersAfterZero, err := e.svc.Rosters(ctx, []uuid.UUID{sHit, sHealthy})
	if err != nil {
		t.Fatal(err)
	}
	rHealthyAfter, _ := rosterOf(rostersAfterZero, sHealthy, nHealthy)
	for _, ru := range rHealthyAfter.Users {
		if ru.UUID == oldUUID || ru.UUID == newUUID {
			t.Fatalf("grace_hours=0 后健康服务器仍残留前代 UUID %s", ru.UUID)
		}
	}
}
