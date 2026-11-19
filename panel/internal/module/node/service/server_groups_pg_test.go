package service

import (
	"testing"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 服务器组：建组、放进两台服务器、心跳新鲜才算在线、移出与删组、重名与旧版本被拒。
func TestServerGroupsPG(t *testing.T) {
	e, ctx := newInvEnv(t)
	a := e.readyServer(t, ctx, "入口甲")
	b := e.readyServer(t, ctx, "入口乙")
	if err := e.exec(ctx, `UPDATE servers SET last_heartbeat_at = now() WHERE id = ?`, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.exec(ctx, `UPDATE servers SET last_heartbeat_at = now() - interval '1 hour' WHERE id = ?`, b.ID); err != nil {
		t.Fatal(err)
	}

	dom := " Entry.Example.TEST "
	g, err := e.svc.CreateServerGroup(ctx, ServerGroupInput{Name: e.name("入口组"), Domain: &dom})
	if err != nil {
		t.Fatal(err)
	}
	if g.Domain == nil || *g.Domain != "entry.example.test" {
		t.Fatalf("域名应规整为小写：%v", g.Domain)
	}
	err = e.invSavepoint(t, ctx, func() error {
		_, err := e.svc.CreateServerGroup(ctx, ServerGroupInput{Name: g.Name})
		return err
	})
	if invWantCode(t, err, errs.Conflict); false {
		t.Fatalf("重名应 409：%v", err)
	}
	bad := "https://x.example.test/p"
	if _, err := e.svc.CreateServerGroup(ctx, ServerGroupInput{Name: e.name("坏域名"), Domain: &bad}); err == nil {
		t.Fatal("带协议的域名应被拒")
	}

	for _, s := range []Server{a, b} {
		if err := e.svc.SetServerGroup(ctx, s.ID, &g.ID); err != nil {
			t.Fatal(err)
		}
	}
	got, err := e.svc.ServerGroupByID(ctx, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Members) != 2 || got.OnlineCount != 1 {
		t.Fatalf("两台成员、一台在线：%+v", got)
	}
	for _, m := range got.Members {
		if m.Online != (m.ID == a.ID) {
			t.Fatalf("在线判断不对：%+v", m)
		}
	}

	// 旧版本改名被拒；新版本可改，并可清空域名
	name := e.name("改名后")
	_, err = e.svc.PatchServerGroup(ctx, g.ID, ServerGroupPatch{RowVersion: got.RowVersion + 5, Name: &name})
	if invWantCode(t, err, errs.Conflict); false {
		t.Fatalf("旧版本应 409：%v", err)
	}
	var none *string
	patched, err := e.svc.PatchServerGroup(ctx, g.ID, ServerGroupPatch{RowVersion: got.RowVersion, Name: &name, Domain: &none})
	if err != nil || patched.Name != name || patched.Domain != nil {
		t.Fatalf("改名并清空域名：%+v %v", patched, err)
	}

	// 移出一台；删组后另一台自动脱离，服务器本身还在
	if err := e.svc.SetServerGroup(ctx, b.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.DeleteServerGroup(ctx, g.ID); err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.ServerGroupByID(ctx, g.ID)
	if invWantCode(t, err, errs.NotFound); false {
		t.Fatalf("删组后应 404：%v", err)
	}
	var gid *string
	if err := e.row(ctx, `SELECT group_id::text FROM servers WHERE id = ?`, a.ID).Scan(&gid); err != nil || gid != nil {
		t.Fatalf("成员应已脱离：%v %v", gid, err)
	}
	if err := e.svc.SetServerGroup(ctx, a.ID, &g.ID); err == nil {
		t.Fatal("放进已删除的组应被拒")
	}
}
