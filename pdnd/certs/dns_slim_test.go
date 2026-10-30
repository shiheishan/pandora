//go:build slim

package certs

import (
	"slices"
	"strings"
	"testing"
)

// 真正的瘦身构建（go test -tags slim）：名单里没有那五家，选了它们明确报错，别家照常。

func TestSlimBuildDropsHeavyVendors(t *testing.T) {
	if !slimBuild {
		t.Fatal("-tags slim 下 slimBuild 应为真")
	}
	names := DNSProviderNames()
	if len(names) != 16 {
		t.Fatalf("瘦身构建应剩 16 家，得 %d：%v", len(names), names)
	}
	for _, gone := range []string{"azuredns", "gcloud", "huaweicloud", "linode", "route53"} {
		if slices.Contains(names, gone) {
			t.Errorf("瘦身构建名单里不该有 %s", gone)
		}
	}
	for _, kept := range []string{"cloudflare", "alidns", "tencentcloud", "ovh", "porkbun"} {
		if !slices.Contains(names, kept) {
			t.Errorf("瘦身构建名单里应保留 %s", kept)
		}
	}
}

// 名单里登记的每一家都得能走到自己的构造函数（缺凭据时报 SDK 自己的错），不能是被漏标成「轻量」的重量级托管商。
func TestSlimBuildAdvertisedVendorsAreReal(t *testing.T) {
	for _, name := range DNSProviderNames() {
		_, err := dnsProviders[name]()
		if err != nil && strings.Contains(err.Error(), "slim build") {
			t.Errorf("%s 在名单里却报瘦身构建：%v", name, err)
		}
	}
}
