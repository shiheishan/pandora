package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// testRenewURL 接在 TestApplyApproveFlow 里（分销商已通过、在用）：续费链接的保存、拒绝、清空，暂停后不露也不能改，
// 后台看得到、只能清、只记一条审计。结束时恢复成在用、没填。
func testRenewURL(t *testing.T, e *env, uctx, actx context.Context, user uuid.UUID) {
	t.Helper()
	shown := func() string {
		t.Helper()
		b, err := e.svc.ImportBrand(e.ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		return b.RenewURL
	}
	mine := func() string {
		t.Helper()
		me, err := e.svc.MyReseller(uctx)
		if err != nil {
			t.Fatal(err)
		}
		return me.RenewURL
	}
	// http 的店铺也收（00255）：先存一次，库里的 CHECK 要放行
	if err := e.svc.SetRenewURL(uctx, "http://shop.example.com/buy"); err != nil || shown() != "http://shop.example.com/buy" {
		t.Fatalf("http 链接应存得下：%q %v", shown(), err)
	}
	const link = "https://shop.example.com/buy?gid=5"
	if err := e.svc.SetRenewURL(uctx, " https://Shop.example.com/buy?gid=5 "); err != nil {
		t.Fatal(err)
	}
	if shown() != link || mine() != link {
		t.Fatalf("保存后导入页 %q、总览 %q", shown(), mine())
	}
	var fe *errs.Error
	if err := e.svc.SetRenewURL(uctx, "ftp://shop.example.com/"); !errors.As(err, &fe) || fe.Fields["renew_url"] == "" {
		t.Fatalf("不是 http(s) 的链接应 422 带 renew_url，got %v", err)
	}
	if shown() != link {
		t.Fatalf("拒掉的那次不该改库 %q", shown())
	}
	status := func(v string) {
		t.Helper()
		if err := e.svc.AdminUpdateReseller(actx, user, ResellerUpdate{Status: &v}); err != nil {
			t.Fatal(err)
		}
	}
	status(StatusSuspended)
	if shown() != "" {
		t.Fatalf("暂停后导入页不该再有续费链接 %q", shown())
	}
	if err := e.svc.SetRenewURL(uctx, "https://other.example.com/"); !errors.Is(err, errSuspended) {
		t.Fatalf("暂停后改续费链接应 403，got %v", err)
	}
	if page, err := e.svc.AdminResellers(actx, "", 20, 0); err != nil || len(page.Items) != 1 || page.Items[0].RenewURL != link {
		t.Fatalf("后台列表应带续费链接：%+v %v", page, err)
	}
	status(StatusActive)
	before := countAction(e.audit.actions, ActionRenewURLChanged)
	for range 2 {
		if err := e.svc.AdminUpdateReseller(actx, user, ResellerUpdate{ClearRenewURL: true}); err != nil {
			t.Fatal(err)
		}
	}
	if shown() != "" || mine() != "" {
		t.Fatalf("后台清掉后应为空：%q %q", shown(), mine())
	}
	if n := countAction(e.audit.actions, ActionRenewURLChanged) - before; n != 1 {
		t.Fatalf("清两次应只记一条审计，got %d", n)
	}
}
