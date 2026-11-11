package service

// 每台机器自己的节点状态（server_instance_nodes，迁移 00131）：两台机器各报各的心跳与回执，互不覆盖；
// 节点离开这台服务器时整份清掉。环境与夹具在 identity_pg_test.go、server_instances_pg_test.go。

import (
	"strings"
	"testing"
	"time"
)

func TestInstanceNodeStatesPG(t *testing.T) {
	e, ctx := newIdentEnv(t, false)
	sid := seedIdentServer(t, ctx, e, "ready")
	a := identEnroll(t, ctx, e, sid)
	b := identJoin(t, ctx, e, sid)
	ia, ib := authInstance(t, ctx, e, sid, a), authInstance(t, ctx, e, sid, b)
	node := seedIdentNode(t, ctx, e, sid)
	other := seedIdentNode(t, ctx, e, seedIdentServer(t, ctx, e, "ready"))
	at := time.Now()
	shaNew, shaOld := strings.Repeat("a", 64), strings.Repeat("b", 64)

	// A 跑着；B 降级。别的服务器的节点 id 由 SQL 条件忽略
	if err := e.svc.RecordHeartbeat(withInstance(ctx, ia), sid, []NodeRuntime{{NodeID: node, Status: RuntimeRunning}, {NodeID: other, Status: RuntimeRunning}}, nil, at); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.RecordHeartbeat(withInstance(ctx, ib), sid, []NodeRuntime{{NodeID: node, Status: RuntimeDegraded, Reason: "port_in_use"}}, nil, at); err != nil {
		t.Fatal(err)
	}
	// A 装上新版；B 装不上新版、仍在跑旧版
	if err := e.svc.RecordConfigAck(withInstance(ctx, ia), sid, ConfigAck{NodeID: node, SHA256: shaNew, Phase: ConfigSwitched}, at); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.RecordConfigAck(withInstance(ctx, ib), sid, ConfigAck{NodeID: node, SHA256: shaOld, Phase: ConfigSwitched}, at); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.RecordConfigAck(withInstance(ctx, ib), sid, ConfigAck{NodeID: node, SHA256: shaNew, Phase: ConfigFailed, ReasonCode: "bind_failed"}, at); err != nil {
		t.Fatal(err)
	}

	states, err := e.svc.repo.InstanceNodeStates(ctx, sid)
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 2 {
		t.Fatalf("应只有这台服务器两台机器各一行：%+v", states)
	}
	for _, st := range states {
		if st.NodeID != node {
			t.Fatalf("别的服务器的节点不该记进来：%+v", st)
		}
		switch st.InstanceID {
		case ia:
			if st.RuntimeStatus == nil || *st.RuntimeStatus != RuntimeRunning || st.AppliedSHA256 == nil || *st.AppliedSHA256 != shaNew || st.FailedSHA256 != nil {
				t.Fatalf("A 应在跑新版：%+v", st)
			}
		case ib:
			if st.RuntimeStatus == nil || *st.RuntimeStatus != RuntimeDegraded || st.AppliedSHA256 == nil || *st.AppliedSHA256 != shaOld ||
				st.FailedSHA256 == nil || *st.FailedSHA256 != shaNew {
				t.Fatalf("B 应降级、旧版在服务、新版装不上：%+v", st)
			}
		default:
			t.Fatalf("不认识的实例：%+v", st)
		}
	}

	// 机器列表按机器汇总运行状态（草稿节点不在期望里，期望为 0）
	list, err := e.svc.ServerInstances(ctx, sid)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list {
		want := InstanceNodeSummary{Running: 1}
		if v.ID == ib {
			want = InstanceNodeSummary{Degraded: 1}
		}
		if v.Nodes != want {
			t.Fatalf("机器 %s 汇总 = %+v，想要 %+v", v.ID, v.Nodes, want)
		}
	}

	// A 再报一拍状态没变：只在变了时写，state_at 不动
	var before, after time.Time
	readAt := func(dst *time.Time) {
		t.Helper()
		if err := e.row(ctx, `SELECT runtime_state_at FROM server_instance_nodes WHERE instance_id = ? AND node_id = ?`, ia, node).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	readAt(&before)
	if err := e.svc.RecordHeartbeat(withInstance(ctx, ia), sid, []NodeRuntime{{NodeID: node, Status: RuntimeRunning}}, nil, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	readAt(&after)
	if !after.Equal(before) {
		t.Fatalf("状态没变不该重写：%v → %v", before, after)
	}

	// 解绑：上一台服务器各机器报的不再算数
	var ver int64
	if err := e.row(ctx, `SELECT row_version FROM nodes WHERE id = ?`, node).Scan(&ver); err != nil {
		t.Fatal(err)
	}
	if ok, err := e.svc.repo.SetNodeServer(ctx, node, ver, nil, nil, nil); err != nil || !ok {
		t.Fatalf("解绑应成功：%v %v", ok, err)
	}
	var n int64
	if err := e.row(ctx, `SELECT count(*) FROM server_instance_nodes WHERE node_id = ?`, node).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("解绑后应清掉每台机器的状态，还剩 %d 行", n)
	}
}
