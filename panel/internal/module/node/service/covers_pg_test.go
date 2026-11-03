package service

import (
	"errors"
	"testing"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

func wantErrCode(t *testing.T, err error, code errs.Code) {
	t.Helper()
	var ee *errs.Error
	if !errors.As(err, &ee) || ee.Code != code {
		t.Fatalf("err = %v，想要错误码 %s", err, code)
	}
}

func TestCoverHostsPG(t *testing.T) {
	env, ctx := newInvEnv(t)

	// 1. 设置 → 列表与 CoverHosts 一致；域名转小写、地址取规范写法
	got, err := env.svc.PutCoverHost(ctx, "203.0.113.10", "CDN.Example.org")
	if err != nil {
		t.Fatalf("PutCoverHost: %v", err)
	}
	if got.Address != "203.0.113.10" || got.CoverHost != "cdn.example.org" {
		t.Fatalf("写后: %+v", got)
	}
	if _, err := env.svc.PutCoverHost(ctx, "198.51.100.20", "edge.example.org"); err != nil {
		t.Fatalf("第二条: %v", err)
	}
	list, err := env.svc.ListCoverHosts(ctx)
	if err != nil || len(list) != 2 || list[0].Address != "198.51.100.20" || list[1].Address != "203.0.113.10" {
		t.Fatalf("列表: %+v err=%v", list, err)
	}
	m, err := env.svc.CoverHosts(ctx)
	if err != nil || len(m) != 2 || m["203.0.113.10"] != "cdn.example.org" || m["198.51.100.20"] != "edge.example.org" {
		t.Fatalf("CoverHosts: %v err=%v", m, err)
	}

	// 2. 同一地址再设 → 改写，不新增
	if _, err := env.svc.PutCoverHost(ctx, "203.0.113.10", "cdn2.example.org"); err != nil {
		t.Fatalf("改写: %v", err)
	}
	if m, _ := env.svc.CoverHosts(ctx); len(m) != 2 || m["203.0.113.10"] != "cdn2.example.org" {
		t.Fatalf("改写后: %v", m)
	}

	// 3. 校验：地址只收 IPv4，域名要是点分小写域名
	for _, addr := range []string{"", "not-an-ip", "2001:db8::1", "203.0.113.256"} {
		_, err := env.svc.PutCoverHost(ctx, addr, "ok.example.org")
		wantErrCode(t, err, errs.ValidationFailed)
	}
	for _, host := range []string{"", "nodots", "a..b.com", "-a.example.org", "under_score.example.org", "示例.中国", "a b.example.org"} {
		_, err := env.svc.PutCoverHost(ctx, "192.0.2.77", host)
		wantErrCode(t, err, errs.ValidationFailed)
	}

	// 4. 删除：删得掉，再删 404，地址写法不对 422
	if err := env.svc.DeleteCoverHost(ctx, "198.51.100.20"); err != nil {
		t.Fatalf("DeleteCoverHost: %v", err)
	}
	wantErrCode(t, env.svc.DeleteCoverHost(ctx, "198.51.100.20"), errs.NotFound)
	wantErrCode(t, env.svc.DeleteCoverHost(ctx, "bad"), errs.ValidationFailed)
	if m, _ := env.svc.CoverHosts(ctx); len(m) != 1 {
		t.Fatalf("删后: %v", m)
	}

	// 6. 伪装域名不能给两个地址用（放最后：唯一约束冲突会让测试共用的事务作废）
	_, err = env.svc.PutCoverHost(ctx, "192.0.2.77", "cdn2.example.org")
	wantErrCode(t, err, errs.Conflict)
}
