package service

// 防御表补服务器名（defense_names.go）的 PostgreSQL 集成测试：名字经节点侧端口读 node 的表，排序在本模块做。

import (
	"bytes"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/security/repo"
)

// 按服务器名排序（库的 C 排序，区分大小写），同名按 id 字节序；服务器表里没有的行去掉（与迁入前的内连接同效）。
func TestWithServerNamesOrderAndDropPG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	suffix := poolRandName(t, "")
	server := func(name string) uuid.UUID {
		t.Helper()
		id := seedTrafficServer(t, ctx, e)
		e.mustExec(t, ctx, `UPDATE servers SET name = ? WHERE id = ?`, name, id)
		return id
	}
	b, upper, a := server("dsv-b-"+suffix), server("dsv-B-"+suffix), server("dsv-a-"+suffix)
	// 未删除的服务器名唯一；已删除的服务器照样有名字（防御表里留着它的历史），所以同名的一对先删掉一台
	same1 := server("dsv-same-" + suffix)
	e.mustExec(t, ctx, `UPDATE servers SET deleted_at = now() WHERE id = ?`, same1)
	same2 := server("dsv-same-" + suffix)
	if bytes.Compare(same1[:], same2[:]) > 0 {
		same1, same2 = same2, same1
	}
	missing := uuid.New()
	var rows []repo.DefenseServerRow
	for _, id := range []uuid.UUID{same2, b, missing, a, same1, upper} {
		rows = append(rows, repo.DefenseServerRow{ServerID: id})
	}
	out, err := e.svc.withServerNames(ctx, rows)
	if err != nil {
		t.Fatal(err)
	}
	var got []uuid.UUID
	for _, r := range out {
		if r.ServerName == "" {
			t.Fatalf("留下的行都应有名字：%+v", r)
		}
		got = append(got, r.ServerID)
	}
	if want := []uuid.UUID{upper, a, b, same1, same2}; !slices.Equal(got, want) {
		t.Fatalf("顺序应是 B、a、b、同名按 id，且去掉不存在的服务器：得 %v，期望 %v", got, want)
	}
}
