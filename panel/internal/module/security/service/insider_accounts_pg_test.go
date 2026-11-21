package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/testkit"
)

type fakeSwitches struct{ on bool }

func (f *fakeSwitches) SwitchEnabled(context.Context, string) (bool, error) { return f.on, nil }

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
	e.svc.UseSwitches(&fakeSwitches{on: true})
	if err := e.svc.Reload(e.ctx); err != nil {
		t.Fatal(err)
	}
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
	e.svc.UseSwitches(&fakeSwitches{on: true})
	if err := e.svc.Reload(e.ctx); err != nil {
		t.Fatal(err)
	}
	u := e.user("rollback@example.test")
	if _, err := e.svc.AddInsiderAccount(e.ctx, u, ""); err == nil {
		t.Fatal("换身份失败应报错")
	}
	if e.svc.IsInsiderAccount(u) {
		t.Fatal("失败后快照应撤回")
	}
}

// 发布开关关着：不能入组；已在组里的账号快照也不生效（照旧拿真订阅）；打开后重读才生效。
func TestInsiderAccountReleaseSwitchPG(t *testing.T) {
	e := newPGEnv(t)
	e.svc.UseNodeIdentityRotator(&fakeRotator{})
	sw := &fakeSwitches{on: true}
	e.svc.UseSwitches(sw)
	u := e.user("switch@example.test")
	if err := e.svc.Reload(e.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AddInsiderAccount(e.ctx, u, ""); err != nil {
		t.Fatal(err)
	}
	sw.on = false
	if err := e.svc.Reload(e.ctx); err != nil {
		t.Fatal(err)
	}
	if e.svc.IsInsiderAccount(u) {
		t.Fatal("开关关着时组内账号不该走假线路")
	}
	if _, err := e.svc.AddInsiderAccount(e.ctx, e.user("other@example.test"), ""); err == nil {
		t.Fatal("开关关着时不能入组")
	}
	sw.on = true
	if err := e.svc.Reload(e.ctx); err != nil || !e.svc.IsInsiderAccount(u) {
		t.Fatalf("打开后重读应生效：%v", err)
	}
}
