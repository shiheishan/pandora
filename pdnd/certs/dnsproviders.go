package certs

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/go-acme/lego/v5/challenge"
	"github.com/go-acme/lego/v5/providers/dns/alidns"
	"github.com/go-acme/lego/v5/providers/dns/bunny"
	"github.com/go-acme/lego/v5/providers/dns/cloudflare"
	"github.com/go-acme/lego/v5/providers/dns/desec"
	"github.com/go-acme/lego/v5/providers/dns/digitalocean"
	"github.com/go-acme/lego/v5/providers/dns/duckdns"
	"github.com/go-acme/lego/v5/providers/dns/gandi"
	"github.com/go-acme/lego/v5/providers/dns/godaddy"
	"github.com/go-acme/lego/v5/providers/dns/hetzner"
	"github.com/go-acme/lego/v5/providers/dns/namecheap"
	"github.com/go-acme/lego/v5/providers/dns/namesilo"
	"github.com/go-acme/lego/v5/providers/dns/netlify"
	"github.com/go-acme/lego/v5/providers/dns/ovh"
	"github.com/go-acme/lego/v5/providers/dns/porkbun"
	"github.com/go-acme/lego/v5/providers/dns/tencentcloud"
	"github.com/go-acme/lego/v5/providers/dns/vultr"

	"github.com/aegispanel/nodeagent/core"
)

// DNS-01 支持的托管商：每家的凭据环境变量名见 lego 文档（https://go-acme.github.io/lego/dns/<名字>/）。
// Route 53、Azure DNS、Google Cloud DNS、华为云各带整套云 SDK 和凭据链：面板侧对它们要求显式凭据
// （见 cert_dns.go 的 DNSProviders），避免 SDK 退回去读节点机上的实例角色、本机配置文件之类的环境凭据。
// 这四家加上 Linode（SDK 同样不小）的实现只在缺省构建里链入（dnsvendors_full.go）；
// 瘦身构建（-tags slim）里它们只剩名字，见 dnsHeavy。
// 这份名单与面板 panel/internal/module/node/protocol/cert_dns.go 的 DNSProviders 必须一致，
// 对齐门 pdnd/release/check_native_panel_parity.py 按这里的写法读（别改声明方式）。
var dnsProviders = map[string]func() (challenge.Provider, error){
	"alidns":       dnsCtor(alidns.NewDNSProvider),
	"azuredns":     dnsHeavy("azuredns"),
	"bunny":        dnsCtor(bunny.NewDNSProvider),
	"cloudflare":   dnsCtor(cloudflare.NewDNSProvider),
	"desec":        dnsCtor(desec.NewDNSProvider),
	"digitalocean": dnsCtor(digitalocean.NewDNSProvider),
	"duckdns":      dnsCtor(duckdns.NewDNSProvider),
	"gandi":        dnsCtor(gandi.NewDNSProvider),
	"gcloud":       dnsHeavy("gcloud"),
	"godaddy":      dnsCtor(godaddy.NewDNSProvider),
	"hetzner":      dnsCtor(hetzner.NewDNSProvider),
	"huaweicloud":  dnsHeavy("huaweicloud"),
	"linode":       dnsHeavy("linode"),
	"namecheap":    dnsCtor(namecheap.NewDNSProvider),
	"namesilo":     dnsCtor(namesilo.NewDNSProvider),
	"netlify":      dnsCtor(netlify.NewDNSProvider),
	"ovh":          dnsCtor(ovh.NewDNSProvider),
	"porkbun":      dnsCtor(porkbun.NewDNSProvider),
	"route53":      dnsHeavy("route53"),
	"tencentcloud": dnsCtor(tencentcloud.NewDNSProvider),
	"vultr":        dnsCtor(vultr.NewDNSProvider),
}

// dnsHeavyNames 是带整套 SDK、体积大的托管商，实现放在按构建标签区分的 heavyDNSProviders 里：
// 缺省构建（dnsvendors_full.go）五家齐全，瘦身构建（dnsvendors_slim.go）是空表。
// 上面的名单里用 dnsHeavy 登记的就是这几家，两处必须一致（dns_vendors_test.go 查）。
var dnsHeavyNames = map[string]bool{"azuredns": true, "gcloud": true, "huaweicloud": true, "route53": true, "linode": true}

// dnsHeavy 返回按名字去 heavyDNSProviders 取实现的构造函数；这个构建里没有就报「不含」。
func dnsHeavy(name string) func() (challenge.Provider, error) {
	return func() (challenge.Provider, error) {
		ctor, ok := heavyDNSProviders[name]
		if !ok {
			return nil, errDNSVendorNotBuilt(name)
		}
		return ctor()
	}
}

// errDNSVendorNotBuilt 的文案只用可打印 ASCII：它会作为失败详情上报，而详情只留 ASCII（reason.go 的 cleanDetail），
// 中文会被整段抹掉。
func errDNSVendorNotBuilt(name string) error {
	return fmt.Errorf("this is the slim build of pandora-native and does not include the %s DNS provider; install the full build or pick another provider", name)
}

// dnsVendorBuilt 报告这个二进制里有没有该托管商的实现；不认识的名字也返回 false。
func dnsVendorBuilt(name string) bool {
	if _, known := dnsProviders[name]; !known {
		return false
	}
	if !dnsHeavyNames[name] {
		return true
	}
	_, ok := heavyDNSProviders[name]
	return ok
}

// dnsAliases 是常见的别名（xboard-node 的写法），只在节点端认；面板下发的一律是上面的正名。
var dnsAliases = map[string]string{
	"cf": "cloudflare", "aliyun": "alidns", "tencent": "tencentcloud", "do": "digitalocean",
	"aws": "route53", "azure": "azuredns", "gcp": "gcloud", "googleclouddns": "gcloud", "huawei": "huaweicloud",
}

// dnsEnvDefaults 是个别托管商要补的默认变量，管理员在凭据里填了同名变量就以他的为准。
// Azure：lego 没指定认证方式时走 Azure 默认凭据链，密钥填错会悄悄退到节点机的托管身份、Azure CLI 上去试，
// 报错对不上号；固定成只用凭据里给的客户端密钥。
var dnsEnvDefaults = map[string]map[string]string{
	"azuredns": {"AZURE_AUTH_METHOD": "env"},
}

// dnsEnvWithDefaults 返回要设进进程环境的变量：调用方给的凭据加上该托管商的默认值，不改动传入的 map。
func dnsEnvWithDefaults(dns *core.DNSChallenge) map[string]string {
	if dns == nil {
		return nil
	}
	defaults := dnsEnvDefaults[canonicalDNSProvider(dns.Provider)]
	if len(defaults) == 0 {
		return dns.Env
	}
	merged := make(map[string]string, len(dns.Env)+len(defaults))
	for key, value := range defaults {
		merged[key] = value
	}
	for key, value := range dns.Env {
		merged[key] = value
	}
	return merged
}

func dnsCtor[P challenge.Provider](f func() (P, error)) func() (challenge.Provider, error) {
	return func() (challenge.Provider, error) {
		p, err := f()
		if err != nil {
			return nil, err
		}
		return p, nil
	}
}

// dnsEnvKey 是允许的凭据变量名：大写字母开头，大写字母、数字、下划线。
var dnsEnvKey = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)

// dnsEnvDenied 是不许经凭据字段改写的进程级变量：改它们会改变节点进程自己的行为（动态库、代理、证书信任、路径），
// 不是 DNS 托管商的凭据。
func dnsEnvDenied(key string) bool {
	switch key {
	case "PATH", "HOME", "USER", "SHELL", "TMPDIR", "TZ", "IFS", "GODEBUG", "GOMAXPROCS", "GOGC", "GOMEMLIMIT":
		return true
	}
	for _, prefix := range []string{"LD_", "DYLD_", "SSL_", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "REQUESTS_", "CURL_", "XDG_"} {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

// canonicalDNSProvider 把名字规整成正名；不认识返回 ""。
func canonicalDNSProvider(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if canonical, ok := dnsAliases[name]; ok {
		name = canonical
	}
	if _, ok := dnsProviders[name]; ok {
		return name
	}
	return ""
}

// DNSProviderNames 返回这个二进制里真能用的托管商正名（排序）；瘦身构建里不含带云 SDK 的那几家。
func DNSProviderNames() []string {
	names := make([]string, 0, len(dnsProviders))
	for name := range dnsProviders {
		if dnsVendorBuilt(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// dnsEnvMu 串行化「临时改环境变量」：托管商 SDK 从进程环境读凭据，而同一时刻只能有一份凭据生效。
// 申请本来就只在 Manager 的单个 goroutine 里一件件办，这把锁是兜底。
var dnsEnvMu sync.Mutex

// withDNSEnv 在 fn 执行期间把 env 设进进程环境，结束后还原（原来没有的删掉）。
// 键不合规或在黑名单里直接返回错误，一个也不设。
func withDNSEnv(env map[string]string, fn func() error) error {
	for key := range env {
		if !dnsEnvKey.MatchString(key) || dnsEnvDenied(key) {
			return &issueError{code: ReasonDNSConfigInvalid, err: fmt.Errorf("凭据变量名 %q 不合规", key)}
		}
	}
	dnsEnvMu.Lock()
	defer dnsEnvMu.Unlock()
	old := make(map[string]savedEnv, len(env))
	for key, value := range env {
		prev, had := os.LookupEnv(key)
		old[key] = savedEnv{prev, had}
		if err := os.Setenv(key, value); err != nil {
			restoreDNSEnv(old)
			return err
		}
	}
	defer restoreDNSEnv(old)
	return fn()
}

// savedEnv 是一个环境变量改写前的样子，had 为假表示原来没有。
type savedEnv struct {
	value string
	had   bool
}

func restoreDNSEnv(old map[string]savedEnv) {
	for key, prev := range old {
		if prev.had {
			_ = os.Setenv(key, prev.value)
		} else {
			_ = os.Unsetenv(key)
		}
	}
}

// newDNSProvider 按名字和凭据建托管商，调用方必须已在 withDNSEnv 里。
// 名字不认识、缺凭据都归 ReasonDNSConfigInvalid（改配置才能好，不是临时故障）。
func newDNSProvider(dns *core.DNSChallenge) (challenge.Provider, error) {
	if dns == nil {
		return nil, &issueError{code: ReasonDNSConfigInvalid, err: errors.New("没有 DNS 托管商配置")}
	}
	name := canonicalDNSProvider(dns.Provider)
	if name == "" {
		return nil, &issueError{code: ReasonDNSConfigInvalid, err: fmt.Errorf("不支持的 DNS 托管商 %q", dns.Provider)}
	}
	if !dnsVendorBuilt(name) {
		return nil, &issueError{code: ReasonDNSConfigInvalid, err: errDNSVendorNotBuilt(name)}
	}
	provider, err := dnsProviders[name]()
	if err != nil {
		return nil, &issueError{code: dnsBuildErrorCode(name, err), err: fmt.Errorf("%s：%w", name, err)}
	}
	return provider, nil
}

// dnsBuildsOverNetwork 是构造时就要联网的托管商：Azure 认证并枚举 DNS 区域，华为云查区域对应的项目 ID。
var dnsBuildsOverNetwork = map[string]bool{"azuredns": true, "huaweicloud": true}

// dnsBuildErrorCode 给构造托管商失败定原因码。其余托管商构造只读环境变量，失败一定是配置问题；
// 上面这两家凭据齐备时的失败多半是密钥错、无权限或接口不通（含临时断网），归 dns_provider_failed，
// 免得在管理页误报成「配置无效」。托管商自己报「凭据缺项」的仍是配置问题：lego 的通用文案是
// "some credentials information are missing"，Azure 的认证库是 "missing environment variable"。
func dnsBuildErrorCode(name string, err error) string {
	if !dnsBuildsOverNetwork[name] {
		return ReasonDNSConfigInvalid
	}
	text := err.Error()
	for _, marker := range []string{"credentials information are missing", "missing environment variable"} {
		if strings.Contains(text, marker) {
			return ReasonDNSConfigInvalid
		}
	}
	return ReasonDNSProviderFailed
}

// SlimBuild 报告这个二进制是不是瘦身构建（go build -tags slim）。
func SlimBuild() bool { return slimBuild }
