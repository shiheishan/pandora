package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/testkit"
)

type fakeRotator struct {
	calls []uuid.UUID
	err   error
}

func (f *fakeRotator) RotateNodeIdentities(_ context.Context, id uuid.UUID) (int, error) {
	f.calls = append(f.calls, id)
	return 2, f.err
}

// 入组：写记录、换节点身份、进快照；重复入组什么都不再做；重读后快照仍在。
func TestInsiderAccountAddPG(t *testing.T) {
	e := newPGEnv(t)
	rot := &fakeRotator{}
	e.svc.UseNodeIdentityRotator(rot)
	u := e.user("insider@example.test")
	if e.svc.IsInsiderAccount(u) {
		t.Fatal("没入组前不该在快照里")
	}
	added, err := e.svc.AddInsiderAccount(e.ctx, u, "确认")
	if err != nil || !added || !e.svc.IsInsiderAccount(u) || len(rot.calls) != 1 {
		t.Fatalf("入组：%v %v 快照=%v 调用=%d", added, err, e.svc.IsInsiderAccount(u), len(rot.calls))
	}
	added, err = e.svc.AddInsiderAccount(e.ctx, u, "再来")
	if err != nil || added || len(rot.calls) != 1 {
		t.Fatalf("重复入组应什么都不做：%v %v 调用=%d", added, err, len(rot.calls))
	}
	if err := e.svc.Reload(e.ctx); err != nil || !e.svc.IsInsiderAccount(u) {
		t.Fatalf("重读后快照应还在：%v", err)
	}
	rows, err := e.svc.ListInsiderAccounts(e.ctx)
	if err != nil || len(rows) != 1 || rows[0].Email != "insider@example.test" || rows[0].Reason != "确认" {
		t.Fatalf("列表：%+v %v", rows, err)
	}
	// 永不移出：库里拒绝改与删
	conn := testkit.DB(t).Conn(e.ctx)
	for _, sql := range []string{"DELETE FROM guard_insider_accounts", "UPDATE guard_insider_accounts SET reason = 'x'", "TRUNCATE guard_insider_accounts"} {
		if err := conn.Exec("SAVEPOINT ia").Error; err != nil {
			t.Fatal(err)
		}
		if conn.Exec(sql).Error == nil {
			t.Fatalf("%s 应被拒绝", sql)
		}
		if err := conn.Exec("ROLLBACK TO SAVEPOINT ia").Error; err != nil {
			t.Fatal(err)
		}
	}
}

// 换节点身份失败：整笔回滚，快照撤回，账号不在组里。
func TestInsiderAccountAddRollsBackOnRotateFailurePG(t *testing.T) {
	e := newPGEnv(t)
	e.svc.UseNodeIdentityRotator(&fakeRotator{err: errors.New("boom")})
	u := e.user("rollback@example.test")
	if _, err := e.svc.AddInsiderAccount(e.ctx, u, ""); err == nil {
		t.Fatal("换身份失败应报错")
	}
	if e.svc.IsInsiderAccount(u) {
		t.Fatal("失败后快照应撤回")
	}
}
