package render

// Clash Meta 的伪装域名：节点 server 写伪装域名，真实入口 IP 只由这个用户专属的私有 DoH 解析。
//
// 必须用 proxy-server-nameserver-policy：模板里设了 proxy-server-nameserver 时，nameserver-policy 对节点域名不生效
// （mihomo v1.19 实测）。私有 DoH 不通时 mihomo 直接连不上、不会回落到公网解析，所以不会把握手发给伪装域名背后的真实站点。

import (
	"bytes"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// coverLogLevelLine 是内置 Clash 模板里 dns 段要插在后面的那一行。
const coverLogLevelLine = "log-level: info\n"

// clashCoverDNS 生成 dns 段：只管节点域名的解析；nameserver 取 system，与没有 dns 段时客户端的行为一致。
// used 是这份订阅里实际写进节点的伪装域名；排序保证输出稳定。
func clashCoverDNS(used map[string]struct{}, dohURL string) string {
	names := make([]string, 0, len(used))
	for n := range used {
		names = append(names, n)
	}
	slices.Sort(names)
	var b strings.Builder
	b.WriteString("unified-delay: true\ndns:\n  enable: true\n  default-nameserver: [223.5.5.5, 119.29.29.29]\n  nameserver: [system]\n  proxy-server-nameserver: [system]\n  proxy-server-nameserver-policy:\n")
	for _, n := range names {
		b.WriteString("    " + strconv.Quote(n) + ": [" + strconv.Quote(dohURL) + "]\n")
	}
	return b.String()
}

// withClashCoverDNS 把 dns 段插在内置模板的 log-level 行后面；没有伪装域名时原样返回。
func withClashCoverDNS(body []byte, used map[string]struct{}, dohURL string) []byte {
	if len(used) == 0 {
		return body
	}
	block := clashCoverDNS(used, dohURL)
	return bytes.Replace(body, []byte(coverLogLevelLine), []byte(coverLogLevelLine+block), 1)
}

// stashCoverUsable 判断能不能给 Stash 写伪装域名：Stash 的 dns 段只有整份 proxy-server-nameserver（没有按域名指定的写法），
// 所有代理服务器域名都会去问私有 DoH，而它只认伪装域名，所以只在每个节点的地址要么是 IP 字面量、要么是伪装域名时才用。
func stashCoverUsable(real, info []Node, covers map[string]string) bool {
	for _, list := range [][]Node{real, info} {
		for _, n := range list {
			if covers[n.Host] != "" {
				continue
			}
			if _, err := netip.ParseAddr(n.Host); err != nil {
				return false
			}
		}
	}
	return len(covers) > 0
}

// withStashCoverDNS 把 dns 段插在内置模板的 log-level 行后面。依据 Stash 文档（stash.wiki 内置 DNS 服务）：
// proxy-server-nameserver 专门解析代理服务器的域名、不走代理规则，支持 DoH；default-nameserver 解析 DoH 服务器自己的域名，只能写 IP。
// 没有伪装域名时原样返回。
func withStashCoverDNS(body []byte, used map[string]struct{}, dohURL string) []byte {
	if len(used) == 0 {
		return body
	}
	block := "dns:\n  default-nameserver: [223.5.5.5, 119.29.29.29]\n  proxy-server-nameserver: [" + strconv.Quote(dohURL) + "]\n"
	return bytes.Replace(body, []byte(coverLogLevelLine), []byte(coverLogLevelLine+block), 1)
}

// clashCoverIgnoredBy 列出确认不按订阅里 dns 段解析节点域名的 Clash 系客户端：写了伪装域名它们会把域名解析到
// 伪装域名背后的真实站点、节点连不上，所以这些客户端照旧拿真实地址。
// Nextin（星拓，iOS）：2026-11-03 实测同一份订阅在 Clash Verge 能连、在 Nextin 里伪装域名的节点连不上，
// 且 Nextin 没有向私有 DoH 发过查询；它的文档只说缺 dns 段时会补默认值，没写订阅里的 dns 是否生效。
func clashCoverIgnoredBy(ua string) bool {
	return strings.Contains(strings.ToLower(ua), "nextin")
}
