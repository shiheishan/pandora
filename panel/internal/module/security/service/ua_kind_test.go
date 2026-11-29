package service

import (
	"context"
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

// 链接预览与空 UA 带令牌拉订阅直接拒收、只记拦截（2026-11-29 用户定，不发预警）；脚本只记一条观察照常放行；
// 常规客户端、没带令牌、网站范围、UA 放行名单都不受影响；监控模式只记不拦。
func TestCheckRejectsLinkPreview(t *testing.T) {
	ctx := context.Background()
	s, _, _, _ := blockReportService(t, true, ModeEnforce)
	cases := []struct {
		ua, token, want string
	}{
		{"TelegramBot (like TwitterBot)", goodToken, DecisionBlock},
		{"DingTalkBot-LinkService/1.0", goodToken, DecisionBlock},
		{"", goodToken, DecisionBlock},
		{"  ", goodToken, DecisionBlock},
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
	reasons := map[string]string{}
	for len(s.events) > 0 {
		e := <-s.events
		reasons[e.UserAgent] = e.Reason + "/" + e.Verdict
	}
	for ua, want := range map[string]string{"TelegramBot (like TwitterBot)": ReasonLinkPreview + "/" + VerdictBlocked, "": ReasonEmptyUA + "/" + VerdictBlocked, "curl/8.5.0": ReasonScriptUA + "/" + VerdictObserve} {
		if reasons[ua] != want {
			t.Fatalf("%q 应记 %s，得到 %q（全部 %v）", ua, want, reasons[ua], reasons)
		}
	}
	if _, ok := reasons["clash-verge/v2.0.0"]; ok {
		t.Fatalf("常规客户端不该记事件: %v", reasons)
	}
	mon, _, _, _ := blockReportService(t, true, ModeMonitor)
	if got := mon.Check(ctx, ScopeSubscription, "198.51.100.7", "TelegramBot (like TwitterBot)", goodToken); got != DecisionPass {
		t.Fatalf("监控模式只记不拦: %s", got)
	}
}
