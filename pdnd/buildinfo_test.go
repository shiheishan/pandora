package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/aegispanel/nodeagent/certs"
)

func TestBuildInfoReportsFlavorAndProviders(t *testing.T) {
	old := buildVersion
	t.Cleanup(func() { buildVersion = old })
	buildVersion = "2026.10.30-test"

	var out bytes.Buffer
	if err := printBuildInfo(&out); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("应是单行 JSON：%q", out.String())
	}
	var got buildInfo
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("输出不是 JSON：%v\n%s", err, out.String())
	}
	if got.Version != "2026.10.30-test" {
		t.Fatalf("version = %q", got.Version)
	}
	if !slices.Equal(got.DNSProviders, certs.DNSProviderNames()) {
		t.Fatalf("dns_providers = %v，应等于 DNSProviderNames %v", got.DNSProviders, certs.DNSProviderNames())
	}
	wantBuild, wantCount := "full", 21
	if certs.SlimBuild() {
		wantBuild, wantCount = "slim", 16
	}
	if got.Build != wantBuild || len(got.DNSProviders) != wantCount {
		t.Fatalf("build=%q 托管商 %d 家，期望 %q %d 家", got.Build, len(got.DNSProviders), wantBuild, wantCount)
	}
	if certs.SlimBuild() == slices.Contains(got.DNSProviders, "route53") {
		t.Fatalf("route53 是否在清单里应与构建风味相反：build=%s %v", got.Build, got.DNSProviders)
	}
}
