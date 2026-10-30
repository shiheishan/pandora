package certs

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/aegispanel/nodeagent/core"
)

// 带大体积 SDK 的五家托管商按构建标签拆开（dnsvendors_full.go / dnsvendors_slim.go）：
// 缺省构建里 21 家齐全，瘦身构建里这五家只剩名字。

func TestHeavyVendorBookkeepingIsConsistent(t *testing.T) {
	for name := range dnsHeavyNames {
		if _, ok := dnsProviders[name]; !ok {
			t.Errorf("%s 在 dnsHeavyNames 里，却不在 dnsProviders 名单中", name)
		}
	}
	for name := range heavyDNSProviders {
		if !dnsHeavyNames[name] {
			t.Errorf("heavyDNSProviders 里有 %s，dnsHeavyNames 里没有", name)
		}
	}
	if slimBuild {
		if len(heavyDNSProviders) != 0 {
			t.Fatalf("瘦身构建里 heavyDNSProviders 应为空，得 %v", slices.Sorted(maps.Keys(heavyDNSProviders)))
		}
		return
	}
	if len(heavyDNSProviders) != len(dnsHeavyNames) {
		t.Fatalf("缺省构建应带齐 %d 家重量级托管商，得 %v", len(dnsHeavyNames), slices.Sorted(maps.Keys(heavyDNSProviders)))
	}
}

// 在缺省构建里模拟瘦身：清空 heavyDNSProviders 的效果必须和真正的瘦身构建一致——名单里少五家、
// 选了它们明确报「瘦身构建」（配置问题，不是接口故障）、其余托管商不受影响。
func TestOmittedHeavyVendorIsRejectedClearly(t *testing.T) {
	saved := maps.Clone(heavyDNSProviders)
	clear(heavyDNSProviders)
	t.Cleanup(func() { maps.Copy(heavyDNSProviders, saved) })

	names := DNSProviderNames()
	if len(names) != len(dnsProviders)-len(dnsHeavyNames) {
		t.Fatalf("瘦身后应少 %d 家，得 %d 家：%v", len(dnsHeavyNames), len(names), names)
	}
	for name := range dnsHeavyNames {
		if slices.Contains(names, name) {
			t.Errorf("瘦身后名单里不该有 %s", name)
		}
		// 名字和别名仍然认得，这样报错能指到具体原因，而不是笼统的「不支持」。
		if canonicalDNSProvider(name) != name {
			t.Errorf("%s 应仍能解析（为了给出明确的报错）", name)
		}
	}

	for _, provider := range []string{"route53", "aws", "azuredns", "gcloud", "huaweicloud", "linode"} {
		dns := &core.DNSChallenge{Provider: provider, Env: map[string]string{}}
		_, err := newDNSProvider(dns)
		if err == nil {
			t.Fatalf("%s：瘦身构建里应被拒绝", provider)
		}
		code, detail, _ := classify(err)
		if code != ReasonDNSConfigInvalid {
			t.Errorf("%s：应归 %s（改配置或换完整版才能好），得 %s", provider, ReasonDNSConfigInvalid, code)
		}
		if !strings.Contains(detail, "slim build") || !strings.Contains(detail, "full build") {
			t.Errorf("%s：报错应指明是 slim build、让换 full build，得 %q", provider, detail)
		}
	}

	cf := &core.DNSChallenge{Provider: "cloudflare", Env: map[string]string{"CLOUDFLARE_DNS_API_TOKEN": "t"}}
	err := withDNSEnv(dnsEnvWithDefaults(cf), func() error {
		p, err := newDNSProvider(cf)
		if err == nil && p == nil {
			t.Fatal("provider 为空")
		}
		return err
	})
	if err != nil {
		t.Fatalf("瘦身不该影响其余托管商：%v", err)
	}
}

// 缺省构建（发布的主制品）一家不少：名单 21 家，五家重量级托管商都有 SDK 实现。
// 不在这里直接构造它们：不带凭据时 Route 53、Google Cloud 会去探测实例元数据，可能卡在网络上。
func TestFullBuildKeepsEveryVendor(t *testing.T) {
	if slimBuild {
		t.Skip("瘦身构建")
	}
	if got := len(DNSProviderNames()); got != 21 {
		t.Fatalf("缺省构建应带齐 21 家托管商，得 %d", got)
	}
	for name := range dnsHeavyNames {
		if !dnsVendorBuilt(name) || heavyDNSProviders[name] == nil {
			t.Errorf("缺省构建里 %s 应有 SDK 实现", name)
		}
	}
}
