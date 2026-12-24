package service

import (
	"context"
	"net/netip"
	"slices"
	"testing"
	"time"
)

// 节点机换 IP 后，旧地址从最后一次心跳算起 7 天内仍算自家（长连接只在建流时写地址，不能按建流时刻算）；过了 7 天不算。
// 同一台服务器的几台机器各记各的；名单拉黑用的精确地址只含现在在用的。
func TestInfraAddrsFollowInstancePeerPG(t *testing.T) {
	e, ctx := newIdentEnv(t, false)
	sid := seedIdentServer(t, ctx, e, "ready")
	a, b := identEnroll(t, ctx, e, sid), identJoin(t, ctx, e, sid)
	ia, ib := authInstance(t, ctx, e, sid, a), authInstance(t, ctx, e, sid, b)
	now := time.Now().Truncate(time.Microsecond)
	day := 24 * time.Hour
	const ancient, old, cur, other = "8.8.4.1", "8.8.4.2", "8.8.4.3", "2001:4860::7"
	hello := func(inst string, at time.Time) {
		t.Helper()
		id := ia
		if inst == other {
			id = ib
		}
		if err := e.svc.RecordHello(withInstance(ctx, id), sid, Hello{PeerAddr: netip.MustParseAddr(inst)}, at); err != nil {
			t.Fatal(err)
		}
	}
	beat := func(at time.Time) {
		t.Helper()
		mustExecIdent(t, ctx, e, `UPDATE server_instances SET last_heartbeat_at = ? WHERE id = ?`, at, ia)
	}
	hello(ancient, now.Add(-25*day))
	beat(now.Add(-20 * day))
	hello(old, now.Add(-15*day)) // 一条流连了 13 天才换地址
	beat(now.Add(-2 * day))
	hello(cur, now)
	hello(other, now)

	all, err := e.svc.DefenseInfraAddrs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{old, cur, other} {
		if !slices.Contains(all, want) {
			t.Errorf("%s 应算自家：%v", want, all)
		}
	}
	if slices.Contains(all, ancient) {
		t.Errorf("停用超过 7 天的地址不该再算自家：%v", all)
	}
	exact, err := e.svc.DefenseInfraExactAddrs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(exact, cur) || !slices.Contains(exact, other) || slices.Contains(exact, old) {
		t.Errorf("精确地址只该有现在在用的：%v", exact)
	}

	// 服务器退役后近 7 天的仍算（节点还记得它认证过），但不再是「现在的自家地址」
	mustExecIdent(t, ctx, e, `UPDATE servers SET status = 'retired', retired_at = now() WHERE id = ?`, sid)
	if all, err = e.svc.DefenseInfraAddrs(ctx); err != nil || !slices.Contains(all, old) || !slices.Contains(all, cur) {
		t.Errorf("退役后近 7 天的地址仍应算自家：%v %v", all, err)
	}
	if exact, err = e.svc.DefenseInfraExactAddrs(ctx); err != nil || slices.Contains(exact, cur) {
		t.Errorf("退役服务器不该出现在精确地址里：%v %v", exact, err)
	}

	// 停用超过 30 天的在下次建流时清掉
	hello(cur, now.Add(12*day))
	var n int
	if err := e.row(ctx, `SELECT count(*) FROM server_instance_addrs WHERE instance_id = ? AND addr = ?::inet`, ia, ancient).Scan(&n); err != nil || n != 0 {
		t.Errorf("旧地址没清掉：%d %v", n, err)
	}
}

// 没有地址（WebSocket / HTTPS 可能经 CDN）或内网对端都不记；还没记录的机器退回接入时的地址，经代理接入的除外。
func TestInfraAddrsEnrollFallbackPG(t *testing.T) {
	e, ctx := newIdentEnv(t, false)
	sid := seedIdentServer(t, ctx, e, "ready")
	ia := authInstance(t, ctx, e, sid, identEnroll(t, ctx, e, sid))
	now := time.Now()
	for _, h := range []Hello{{}, {PeerAddr: netip.MustParseAddr("10.0.0.5")}} {
		if err := e.svc.RecordHello(withInstance(ctx, ia), sid, h, now); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := e.row(ctx, `SELECT count(*) FROM server_instance_addrs`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("不该记地址：%d %v", n, err)
	}
	has := func(addr string) bool {
		t.Helper()
		all, err := e.svc.DefenseInfraAddrs(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(all, addr)
	}
	mustExecIdent(t, ctx, e, `UPDATE server_instances SET remote_ip = '8.8.4.9', remote_via_proxy = false, last_heartbeat_at = ? WHERE id = ?`, now, ia)
	if !has("8.8.4.9") {
		t.Error("没有记录的机器应退回接入时的地址")
	}
	mustExecIdent(t, ctx, e, `UPDATE server_instances SET remote_via_proxy = true WHERE id = ?`, ia)
	if has("8.8.4.9") {
		t.Error("经代理接入的地址是 CDN 边缘，不该算自家")
	}
}

func mustExecIdent(t *testing.T, ctx context.Context, e *identEnv, q string, args ...any) {
	t.Helper()
	if err := e.exec(ctx, q, args...); err != nil {
		t.Fatal(err)
	}
}
