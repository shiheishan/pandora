package service

// 「客户不能找到我们网站」的端到端核对：站点名与官网域名设成已知值，分销订阅在待激活（第一次拉取）、在用、已到期三种状态下，
// 用各家客户端的 UA 拉取，响应的每个字段（配置名、正文、续费页、托管配置里的订阅地址）里都不能出现站点名、官网域名、零售订阅域名，
// 也不能出现分销商给客户记的备注；托管配置里的订阅地址只能是分销专用域名。

import (
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestResellerPullLeaksNoSiteIdentity(t *testing.T) {
	de := newDeliveryEnv(t, true)
	de.svc.UseResellerBrands(fakeBrands{name: "星河加速"})
	base := de.txCtx()
	ctx := pullCtx(base, "198.51.100.7", "clash-verge/v2.5.8")
	user := newUser(t, de.env, ctx)
	planID, versionID := newPlan(t, de.env, ctx, quotaSpec{MetricTraffic, PeriodCycle, i64(10 * gib)})
	sub, err := de.svc.Provision(ctx, Provision{
		UserID: user, PlanID: planID, PlanVersionID: versionID,
		Price: monthly(), Label: "客户备注 A8812", Actor: Actor{Kind: ActorSystem}, Reseller: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// 零售缺省组与分销专用组各一个域名；官网域名是 testBaseURL（面板对外地址）
	if _, err := de.svc.AdminSaveDomainConfig(adminCtx(ctx, uuid.New()), []DomainGroupInput{
		{Name: "缺省", IsDefault: true, Domains: []Domain{{BaseURL: "https://retail-sub.example.test", Weight: 1}}},
		{Name: "分销", IsReseller: true, Domains: []Domain{{BaseURL: "https://reseller-sub.example.test", Weight: 1}}},
	}); err != nil {
		t.Fatal(err)
	}
	de.svc.extras.snap.Store(nil)
	token := de.tokenOf(t, ctx, sub.ID)

	// 不许出现的东西：站点名（原文与百分号编码）、官网域名、零售订阅域名、备注
	forbidden := []string{"测试站", url.QueryEscape("测试站"), url.PathEscape("测试站"), "panel.example.test", "retail-sub.example.test", "客户备注", "A8812"}
	uas := []string{
		"clash-verge/v2.5.8", "sing-box/1.12.0", "Surge iOS/3000", "Surfboard/2.0.0",
		"Shadowrocket/2070 CFNetwork/1410.0.3", "Stash/2.7.0", "Loon/800", "Quantumult%20X/1.0.0", "curl/8.5.0",
	}
	sawManaged := false
	check := func(stage, ua string) {
		t.Helper()
		res, err := de.svc.Pull(pullCtx(base, "198.51.100.9", ua), PullRequest{Prefix: testPrefix, Token: token})
		if err != nil {
			t.Fatalf("%s %s 拉取: %v", stage, ua, err)
		}
		if res.WebPageURL != "" {
			t.Fatalf("%s %s: 分销订阅不该给续费页，got %q", stage, ua, res.WebPageURL)
		}
		for _, f := range forbidden {
			if strings.Contains(res.ContentDisposition, f) {
				t.Fatalf("%s %s: 配置名里出现 %q: %s", stage, ua, f, res.ContentDisposition)
			}
			if strings.Contains(string(res.Body), f) {
				t.Fatalf("%s %s: 正文里出现 %q", stage, ua, f)
			}
		}
		if strings.Contains(string(res.Body), "reseller-sub.example.test") {
			sawManaged = true
		}
	}

	// 待激活（第一次拉取即激活）与已激活的在用状态
	for _, ua := range uas {
		check("在用", ua)
	}
	// 已到期（续费窗口内）：提示配置也不带续费页
	de.exec(t, ctx, `UPDATE subscriptions SET current_period_start = now() - interval '40 days', current_period_end = now() - interval '2 days' WHERE id = ?`, sub.ID)
	de.exec(t, ctx, `UPDATE quota_balances SET period_start = now() - interval '40 days', period_end = now() - interval '2 days' WHERE subscription_id = ?`, sub.ID)
	for _, ua := range uas {
		res, err := de.svc.Pull(pullCtx(base, "198.51.100.9", ua), PullRequest{Prefix: testPrefix, Token: token})
		if err != nil {
			t.Fatalf("已到期 %s 拉取: %v", ua, err)
		}
		if !res.Expired || res.WebPageURL != "" {
			t.Fatalf("已到期 %s: expired=%v webpage=%q", ua, res.Expired, res.WebPageURL)
		}
		for _, f := range forbidden {
			if strings.Contains(res.ContentDisposition, f) || strings.Contains(string(res.Body), f) {
				t.Fatalf("已到期 %s: 出现 %q", ua, f)
			}
		}
	}
	if !sawManaged {
		t.Fatal("没有任何格式的托管配置里写了分销专用域名：这条核对没覆盖到托管配置，测试失效")
	}
}
