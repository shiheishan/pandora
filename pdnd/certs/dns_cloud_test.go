//go:build !slim

package certs

import (
	"errors"
	"strings"
	"testing"

	"github.com/aegispanel/nodeagent/core"
)

// 带云 SDK 的五家托管商（只在缺省构建里测；瘦身构建没有它们，见 dns_slim_test.go）：名字、别名、凭据缺失、凭据齐备时都得按预期表现。
// Azure 和华为云构造时会联网，用假凭据测它们会向真实端点发请求，所以这两家只测原因码的归类和缺项报错，不测「能建成」。

func TestCloudDNSProvidersAreRegistered(t *testing.T) {
	for _, name := range []string{"azuredns", "gcloud", "huaweicloud", "linode", "route53"} {
		if canonicalDNSProvider(name) != name {
			t.Errorf("%s 没有登记", name)
		}
	}
	aliases := map[string]string{
		"aws": "route53", "azure": "azuredns", "gcp": "gcloud", "googleclouddns": "gcloud", "huawei": "huaweicloud",
		"AWS": "route53", " Azure ": "azuredns",
	}
	for alias, want := range aliases {
		if got := canonicalDNSProvider(alias); got != want {
			t.Errorf("别名 %q 解析成 %q，期望 %q", alias, got, want)
		}
	}
	if got := len(DNSProviderNames()); got != 21 {
		t.Errorf("托管商总数 %d，期望 21", got)
	}
}

func TestCloudDNSProvidersBuildOffline(t *testing.T) {
	serviceAccount := `{"type":"service_account","project_id":"p","private_key_id":"k","private_key":"-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n","client_email":"a@p.iam.gserviceaccount.com","client_id":"1","token_uri":"https://oauth2.googleapis.com/token"}`
	cases := []struct {
		provider string
		env      map[string]string
	}{
		{"linode", map[string]string{"LINODE_TOKEN": "tok"}},
		{"route53", map[string]string{"AWS_ACCESS_KEY_ID": "ak", "AWS_SECRET_ACCESS_KEY": "sk", "AWS_REGION": "us-east-1"}},
		{"gcloud", map[string]string{"GCE_PROJECT": "p", "GCE_SERVICE_ACCOUNT": serviceAccount}},
	}
	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			dns := &core.DNSChallenge{Provider: tc.provider, Env: tc.env}
			err := withDNSEnv(dnsEnvWithDefaults(dns), func() error {
				provider, err := newDNSProvider(dns)
				if err != nil {
					return err
				}
				if provider == nil {
					t.Fatal("provider 为空")
				}
				return nil
			})
			if err != nil {
				t.Fatalf("凭据齐备却建不出托管商: %v", err)
			}
		})
	}
}

func TestCloudDNSProvidersRejectMissingCredentials(t *testing.T) {
	for _, name := range []string{"azuredns", "huaweicloud", "linode"} {
		t.Run(name, func(t *testing.T) {
			dns := &core.DNSChallenge{Provider: name, Env: map[string]string{}}
			err := withDNSEnv(dnsEnvWithDefaults(dns), func() error {
				_, err := newDNSProvider(dns)
				return err
			})
			if err == nil {
				t.Fatalf("%s 没有凭据却建成功了", name)
			}
			code, _, _ := classify(err)
			if code != ReasonDNSConfigInvalid {
				t.Errorf("%s 缺凭据应归 %s，得到 %s：%v", name, ReasonDNSConfigInvalid, code, err)
			}
			if !strings.Contains(err.Error(), name) {
				t.Errorf("错误里应带托管商名，实际：%v", err)
			}
		})
	}
}

func TestDNSBuildErrorCode(t *testing.T) {
	missing := errors.New("azuredns: some credentials information are missing: AZURE_SUBSCRIPTION_ID")
	network := errors.New("azuredns: discover DNS zones: dial tcp: i/o timeout")
	cases := []struct {
		name, provider string
		err            error
		want           string
	}{
		{"联网托管商缺项仍是配置问题", "huaweicloud", missing, ReasonDNSConfigInvalid},
		{"Azure 认证库的缺项文案也是配置问题", "azuredns", errors.New("azuredns: Unable to retrieve valid credentials: missing environment variable AZURE_TENANT_ID"), ReasonDNSConfigInvalid},
		{"联网托管商断网是接口失败", "azuredns", network, ReasonDNSProviderFailed},
		{"华为云认证失败是接口失败", "huaweicloud", errors.New("client build: failed to get project id of region"), ReasonDNSProviderFailed},
		{"不联网的托管商一律是配置问题", "linode", network, ReasonDNSConfigInvalid},
		{"route53 构造不联网", "route53", network, ReasonDNSConfigInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := dnsBuildErrorCode(tc.provider, tc.err); got != tc.want {
				t.Fatalf("得到 %s，期望 %s", got, tc.want)
			}
		})
	}
}

func TestDNSEnvWithDefaults(t *testing.T) {
	azure := &core.DNSChallenge{Provider: "azure", Env: map[string]string{"AZURE_CLIENT_ID": "c"}}
	got := dnsEnvWithDefaults(azure)
	if got["AZURE_AUTH_METHOD"] != "env" || got["AZURE_CLIENT_ID"] != "c" {
		t.Fatalf("Azure 应补 AZURE_AUTH_METHOD=env 并保留原凭据，得到 %#v", got)
	}
	if _, polluted := azure.Env["AZURE_AUTH_METHOD"]; polluted {
		t.Fatal("不许改动传入的凭据 map")
	}

	override := &core.DNSChallenge{Provider: "azuredns", Env: map[string]string{"AZURE_AUTH_METHOD": "msi"}}
	if got := dnsEnvWithDefaults(override); got["AZURE_AUTH_METHOD"] != "msi" {
		t.Fatalf("管理员填的认证方式要优先，得到 %#v", got)
	}

	cf := &core.DNSChallenge{Provider: "cloudflare", Env: map[string]string{"CLOUDFLARE_DNS_API_TOKEN": "t"}}
	if got := dnsEnvWithDefaults(cf); len(got) != 1 || got["CLOUDFLARE_DNS_API_TOKEN"] != "t" {
		t.Fatalf("没有默认值的托管商应原样返回，得到 %#v", got)
	}
	if dnsEnvWithDefaults(nil) != nil {
		t.Fatal("nil 应返回 nil")
	}
}
