package render

// Clash Meta 的伪装域名：节点 server 写伪装域名，真实入口 IP 只由这个用户专属的私有 DoH 解析。
//
// 必须用 proxy-server-nameserver-policy：模板里设了 proxy-server-nameserver 时，nameserver-policy 对节点域名不生效
// （mihomo v1.19 实测）。私有 DoH 不通时 mihomo 直接连不上、不会回落到公网解析，所以不会把握手发给伪装域名背后的真实站点。

import (
	"bytes"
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
