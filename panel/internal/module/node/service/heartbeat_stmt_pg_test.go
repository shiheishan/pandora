package service

import (
	"testing"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/reqstats"
)

// 一拍心跳（带实例、节点运行状态与机器指标）只发一条 SQL。心跳是面板最高频的写路径，
// 每多一条就是每台机器每 30 秒多一次往返和一次提交；拆回多条语句时这里变红。
func TestRecordHeartbeatIsOneStatementPG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	f := newTrafficFixture(t, ctx, e)
	inst := uuid.New()
	e.mustExec(t, ctx, `INSERT INTO server_instances (id, server_id) VALUES (?, ?)`, inst, f.server)

	stats := reqstats.New()
	beatCtx := reqstats.With(withInstance(ctx, inst), stats)
	m := HostMetrics{CPUBp: 100, MemUsedBytes: 1, MemTotalBytes: 2}
	nodes := []NodeRuntime{{NodeID: f.n1, Status: RuntimeRunning}, {NodeID: f.n2, Status: RuntimeDegraded, Reason: "port_in_use"}}
	if err := e.svc.RecordHeartbeat(beatCtx, f.server, nodes, &m, e.svc.now()); err != nil {
		t.Fatal(err)
	}
	if got := stats.SQLCount(); got != 1 {
		t.Fatalf("一拍心跳发了 %d 条 SQL，期望 1", got)
	}
	// 落库是全的：实例心跳、实例上的两份运行状态、nodes 上的状态、指标点
	for q, want := range map[string]int64{
		`SELECT count(*) FROM server_instances WHERE id = '` + inst.String() + `' AND last_heartbeat_at IS NOT NULL`: 1,
		`SELECT count(*) FROM server_instance_nodes WHERE instance_id = '` + inst.String() + `'`:                     2,
		`SELECT count(*) FROM nodes WHERE server_id = '` + f.server.String() + `' AND runtime_status IS NOT NULL`:    2,
		`SELECT count(*) FROM node_metrics WHERE server_id = '` + f.server.String() + `' AND cpu_bp = 100`:           1,
		`SELECT count(*) FROM servers WHERE id = '` + f.server.String() + `' AND last_heartbeat_at IS NOT NULL`:      1,
	} {
		if got := e.count(t, ctx, q); got != want {
			t.Fatalf("%s：得 %d，期望 %d", q, got, want)
		}
	}
}
