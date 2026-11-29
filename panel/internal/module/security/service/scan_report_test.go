package service

import (
	"context"
	"strings"
	"testing"
)

func TestClassifyScanUA(t *testing.T) {
	cases := []struct {
		ua      string
		kind    uaKind
		channel string
	}{
		{"Mozilla/5.0 (iPhone) MicroMessenger/8.0.50", uaPreview, "微信"},
		{"Mozilla/5.0 wxwork/4.1 MicroMessenger/7", uaPreview, "企业微信"},
		{"DingTalkBot-LinkService/1.0", uaPreview, "钉钉"},
		{"Mozilla/5.0 Lark/7.1 Feishu", uaPreview, "飞书"},
		{"TelegramBot (like TwitterBot)", uaPreview, "Telegram"},
		{"Mozilla/5.0 (compatible; Bytespider; spider-feedback@bytedance.com)", uaPreview, "字节跳动"},
		{"Mozilla/5.0 (Linux; Android 13) AlipayClient/10.5", uaPreview, "支付宝"},
		{"curl/8.5.0", uaScript, "curl"},
		{"python-requests/2.31.0", uaScript, "python-requests"},
		{"Go-http-client/1.1", uaScript, "go-http-client"},
		{"Mozilla/5.0 HeadlessChrome/120", uaScript, "mozilla"},
		{"", uaScript, "空 UA"},
		// 真客户端：即使带了 okhttp 之类的库名也不算脚本
		{"clash-verge/v2.5.8", uaOther, ""},
		{"ClashMetaForAndroid/2.11.29 okhttp/4.12", uaOther, ""},
		{"Shadowrocket/2070 CFNetwork/1494", uaOther, ""},
		{"sing-box 1.9.0", uaOther, ""},
		// 普通浏览器不报
		{"Mozilla/5.0 (Windows NT 10.0) Chrome/120 Safari/537.36", uaOther, ""},
	}
	for _, c := range cases {
		k, ch := classifyScanUA(c.ua)
		if k != c.kind || (c.channel != "" && ch != c.channel) {
			t.Errorf("%q: 得到 (%d, %q)，要 (%d, %q)", c.ua, k, ch, c.kind, c.channel)
		}
	}
}

func scanProbe(t *testing.T, enabled bool, mode, ip, ua, token string) []Alert {
	t.Helper()
	s, al, _, _ := blockReportService(t, enabled, mode)
	ctx := context.Background()
	s.Check(ctx, ScopeSubscription, ip, ua, token)
	s.Check(ctx, ScopeSubscription, ip, ua, token)
	s.processBlockReports(ctx)
	return al.got
}

func TestScanReportPreviewAndScript(t *testing.T) {
	got := scanProbe(t, true, ModeEnforce, "198.51.100.1", "DingTalkBot-LinkService/1.0", goodToken)
	if len(got) != 1 {
		t.Fatalf("链接预览同一令牌同一平台短窗口只报一次，得到 %d 条", len(got))
	}
	a := got[0]
	for _, want := range []string{"链接预览", "钉钉", "ke***@example.com", "198.51.100.1", "DingTalkBot", "已拒绝", "2026-"} {
		if !strings.Contains(a.Title+a.Detail+a.Server, want) && want != "2026-" {
			t.Fatalf("缺 %q: %+v", want, a)
		}
	}
	if strings.Contains(a.Detail, "good-token") || strings.Contains(a.Detail, "kevin@") {
		t.Fatalf("不能带令牌或完整邮箱: %s", a.Detail)
	}
	got = scanProbe(t, true, ModeEnforce, "198.51.100.1", "curl/8.5.0", goodToken)
	if len(got) != 1 || got[0].Server != "订阅扫描" || !strings.Contains(got[0].Detail, "curl/8.5.0") || !strings.Contains(got[0].Detail, "已放行") {
		t.Fatalf("脚本拉订阅应出「订阅扫描」: %+v", got)
	}
}

func TestScanReportSkips(t *testing.T) {
	cases := []struct {
		name          string
		enabled       bool
		ip, ua, token string
	}{
		{"开关关着", false, "198.51.100.1", "curl/8.5.0", goodToken},
		{"真客户端", true, "198.51.100.1", "clash-verge/v2.5.8", goodToken},
		{"浏览器", true, "198.51.100.1", "Mozilla/5.0 (Windows NT 10.0) Chrome/120 Safari/537.36", goodToken},
		{"令牌无效", true, "198.51.100.1", "curl/8.5.0", "bad-token-0123456789"},
		// 名单拦下的由拦截报告负责，这里不重复
		{"名单已拦下", true, "203.0.113.9", "curl/8.5.0", goodToken},
	}
	for _, c := range cases {
		got := scanProbe(t, c.enabled, ModeEnforce, c.ip, c.ua, c.token)
		if c.name == "名单已拦下" {
			for _, a := range got {
				if a.Server == "订阅扫描" {
					t.Fatalf("%s：不该出扫描预警: %+v", c.name, a)
				}
			}
			continue
		}
		if len(got) != 0 {
			t.Fatalf("%s：不该出预警，得到 %+v", c.name, got)
		}
	}
}

// 链接预览带令牌拉订阅直接拒收（2026-11-29 用户定「拒绝 + 预警」）；脚本、常规客户端、没带令牌、UA 放行名单都不受影响；监控模式只记不拦。
func TestCheckRejectsLinkPreview(t *testing.T) {
	ctx := context.Background()
	s, _, _, _ := blockReportService(t, true, ModeEnforce)
	cases := []struct {
		ua, token, want string
	}{
		{"TelegramBot (like TwitterBot)", goodToken, DecisionBlock},
		{"DingTalkBot-LinkService/1.0", goodToken, DecisionBlock},
		{"curl/8.5.0", goodToken, DecisionPass},
		{"clash-verge/v2.0.0", goodToken, DecisionPass},
		{"TelegramBot (like TwitterBot)", "", DecisionPass},
	}
	for _, c := range cases {
		if got := s.Check(ctx, ScopeSubscription, "198.51.100.7", c.ua, c.token); got != c.want {
			t.Fatalf("%q 令牌=%q：得到 %s，想要 %s", c.ua, c.token, got, c.want)
		}
	}
	if got := s.Check(ctx, ScopeSite, "198.51.100.7", "TelegramBot (like TwitterBot)", goodToken); got != DecisionPass {
		t.Fatalf("只管订阅范围，网站入口不拦: %s", got)
	}
	allow := newTestService(ModeEnforce, 0, nil, rule(KindUA, ActionAllow, ScopeAll, "telegrambot"))
	if got := allow.Check(ctx, ScopeSubscription, "198.51.100.7", "TelegramBot (like TwitterBot)", goodToken); got != DecisionPass {
		t.Fatalf("UA 放行名单应能豁免: %s", got)
	}
	mon, _, _, _ := blockReportService(t, true, ModeMonitor)
	if got := mon.Check(ctx, ScopeSubscription, "198.51.100.7", "TelegramBot (like TwitterBot)", goodToken); got != DecisionPass {
		t.Fatalf("监控模式只记不拦: %s", got)
	}
}
