package service

import (
	"slices"
	"testing"
)

func TestCheckRetiredRuntimePG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	before, err := e.svc.CheckRetiredRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	server := seedTrafficServer(t, ctx, e)
	node := seedTrafficNode(t, ctx, e, &server, "1.00")
	e.mustExec(t, ctx, `UPDATE nodes SET serving_status = 'retired', retired_at = now(), runtime_reason = 'stale' WHERE id = ?`, node)
	got, err := e.svc.CheckRetiredRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Count != before.Count+1 || !slices.Contains(got.Sample, node.String()) {
		t.Fatalf("应查出退役原因残留：%+v", got)
	}
	e.mustExec(t, ctx, `UPDATE nodes SET runtime_reason = NULL, runtime_state_at = NULL WHERE id = ?`, node)
	got, err = e.svc.CheckRetiredRuntime(ctx)
	if err != nil || got.Count != before.Count {
		t.Fatalf("清理后不应报警：%+v %v", got, err)
	}
}
