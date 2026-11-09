package render

import (
	"strings"
	"testing"
)

// 七七云旧模板（Xboard 库里存的那份）沿用到内置 Meta 模板：策略组、DNS、AI 分流。
// 下面几条都是对着旧模板的行为写的；改模板要连这里一起改。

func clashMetaBody(t *testing.T) string {
	t.Helper()
	body, _, _ := RenderRequest(Request{
		Format:    FormatClash,
		Nodes:     sampleNodes(),
		ProxyUUID: fixtureUUID,
		InfoLines: []string{"剩余流量：1.00 GB"},
	})
	return string(body)
}

func groupLine(t *testing.T, body, name string) string {
	t.Helper()
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "  - {name: "+name+",") {
			return line
		}
	}
	t.Fatalf("没有策略组 %q:\n%s", name, body)
	return ""
}

func TestClashMetaGroupsFollowQiqiyunTemplate(t *testing.T) {
	body := clashMetaBody(t)

	main := groupLine(t, body, "节点选择")
	for _, want := range []string{"自动选择", "故障转移", "DIRECT", `"剩余流量：1.00 GB"`} {
		if !strings.Contains(main, want) {
			t.Fatalf("节点选择缺 %s: %s", want, main)
		}
	}

	failover := groupLine(t, body, "故障转移")
	if !strings.Contains(failover, "type: fallback") || strings.Contains(failover, "剩余流量") {
		t.Fatalf("故障转移应是 fallback 且不含信息节点: %s", failover)
	}
	if auto := groupLine(t, body, "自动选择"); strings.Contains(auto, "剩余流量") || !strings.Contains(auto, "lazy: true") {
		t.Fatalf("自动选择不含信息节点且 lazy: %s", auto)
	}

	// AI：主节点能访问 OpenAI 就跟主节点，否则切到 AI自动
	ai := groupLine(t, body, "AI 服务")
	for _, want := range []string{"type: fallback", "https://api.openai.com/v1/models", "expected-status: 401", "[节点选择, AI自动]"} {
		if !strings.Contains(ai, want) {
			t.Fatalf("AI 服务缺 %s: %s", want, ai)
		}
	}

	// AI自动：排除 OpenAI 不支持的地区（样例里有香港），留日本；候选被排空时靠 REJECT 保底，不回落到别的地区
	aiAuto := groupLine(t, body, "AI自动")
	if strings.Contains(aiAuto, "香港") || !strings.Contains(aiAuto, "日本") || !strings.Contains(aiAuto, "REJECT") {
		t.Fatalf("AI自动成员不对: %s", aiAuto)
	}
	if strings.Contains(aiAuto, "剩余流量") {
		t.Fatalf("AI自动不含信息节点: %s", aiAuto)
	}
}

func TestClashMetaAIAutoNeverFallsBackToBlockedRegion(t *testing.T) {
	// 只有香港节点：AI自动只剩 REJECT，AI 流量宁可失败也不走香港
	body, _, _ := RenderRequest(Request{
		Format:    FormatClash,
		Nodes:     sampleNodes()[:1],
		ProxyUUID: fixtureUUID,
	})
	aiAuto := groupLine(t, string(body), "AI自动")
	if strings.Contains(aiAuto, "香港") || !strings.Contains(aiAuto, "proxies: [REJECT]") {
		t.Fatalf("只有香港节点时 AI自动应只剩 REJECT: %s", aiAuto)
	}
}

func TestClashMetaDNSFollowQiqiyunTemplate(t *testing.T) {
	body := clashMetaBody(t)
	for _, want := range []string{
		"cache-algorithm: arc",
		"prefer-h3: true",
		"tls://dot.pub",
		"https://dns.alidns.com/dns-query",
		"nameserver-policy:",
		"'+.openai.com': ['https://1.1.1.1/dns-query#AI 服务', 'https://8.8.8.8/dns-query#AI 服务']",
		"'+.youtube.com': ['https://1.1.1.1/dns-query#节点选择', 'https://8.8.8.8/dns-query#节点选择']",
		"'+.qq.com': ['https://223.5.5.5/dns-query', 'https://120.53.53.53/dns-query']",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("DNS 缺 %q", want)
		}
	}
	// 国内域名组 DoH 不走代理，国外组必须经策略组
	if strings.Contains(body, "'+.openai.com': ['https://1.1.1.1/dns-query']") {
		t.Fatal("AI 域名的 DoH 必须经 AI 服务")
	}
}

func TestClashMetaCopilotGoesToAIBeforeMicrosoftDirect(t *testing.T) {
	body := clashMetaBody(t)
	ai := strings.Index(body, "DOMAIN-SUFFIX,githubcopilot.com,AI 服务")
	copilot := strings.Index(body, "DOMAIN-SUFFIX,copilot.microsoft.com,AI 服务")
	ms := strings.Index(body, "DOMAIN-SUFFIX,microsoft.com,DIRECT")
	if ai < 0 || copilot < 0 || ms < 0 || copilot > ms {
		t.Fatalf("Copilot 规则缺失或排在 microsoft.com 直连之后: %d %d %d", ai, copilot, ms)
	}
}
