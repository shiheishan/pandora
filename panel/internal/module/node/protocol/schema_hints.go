package protocol

// 协议 schema 里的表单说明与 REALITY 多值字段。单独成文件，免得
// schema.go 的字面量被说明文字淹没（对齐门按正则读那份字面量）。

// ss2022CipherHint 是 Shadowsocks 加密方式的说明：2022 方法的密钥谁来管、哪些客户端不支持。
const ss2022CipherHint = "2022 开头的是 Shadowsocks 2022：服务端密钥由面板按节点生成，用户密钥跟随各自的订阅链接，不用填密码；Clash Premium、Surfboard、Loon、Stash 不支持，这几种订阅里会略过该节点。"

// fallbackHint 是回落字段的说明：回落目标是什么、谁会被转过去。
const fallbackHint = "选填，host:port。回落目标是一个明文 HTTP 站点，认证失败的探测会被转过去，" +
	"让节点看起来像个普通网站；可以填本机（如 127.0.0.1:80 的本机 nginx），不能填内网地址。留空时回一个中性的 404 页面。"

const utlsHint = "客户端模仿的浏览器 TLS 指纹，订阅三种格式都会下发；留空按 chrome。"

const certPathHint = "绝对路径，放在 " + nodeCertificateDir + " 下，例如 " +
	nodeCertificateDir + "example.com/fullchain.pem（见 docs/node-certificates.md）。"

const keyPathHint = "绝对路径，放在 " + nodeCertificateDir + " 下，例如 " +
	nodeCertificateDir + "example.com/privkey.pem。"

const certModeHint = "自动申请：节点端向 Let's Encrypt 申请并自动续期，验证方式见下一项（缺省 HTTP-01，要用本机 80 端口并能从公网访问）。" +
	"证书名字用「客户端 SNI」，没填就用节点的连接地址，可以是公网 IP（证书约 6 天一换）或域名（约 90 天）。" +
	"选自动申请即视为同意 Let's Encrypt 订户协议（https://letsencrypt.org/repository/）。手填：自己把证书放到节点机上，填路径。"

const certChallengeHint = "HTTP-01：节点机 80 端口必须能从公网访问，域名要解析到节点机，IP 也能申请。" +
	"DNS-01：节点端通过 DNS 托管商的 API 写验证用的 TXT 记录，不占用 80 端口，节点在 NAT 或 CDN 后面也行；只能给域名申请，不能给 IP。"

const dnsProviderHint = "域名的 DNS 解析托管在哪家。需要下面「托管商凭据」里的 API 密钥有改这个域名解析记录的权限。"

const dnsEnvHint = "JSON 对象，键是托管商的环境变量名，值是密钥，例如 Cloudflare：{\"CLOUDFLARE_DNS_API_TOKEN\":\"…\"}；" +
	"阿里云：ALICLOUD_ACCESS_KEY + ALICLOUD_SECRET_KEY；腾讯云：TENCENTCLOUD_SECRET_ID + TENCENTCLOUD_SECRET_KEY。" +
	"凭据只会下发到这个节点所在的服务器、只保存在节点进程内存里，保存后读接口不再回显；编辑时留空表示不改。"

// withCertHints 给带证书的协议补上 cert_path / key_path 的说明。
func withCertHints(in map[string]string) map[string]string {
	out := make(map[string]string, len(in)+2)
	for key, value := range in {
		out[key] = value
	}
	out["cert_path"] = certPathHint
	out["key_path"] = keyPathHint
	return out
}

// withCertModeHints 在 withCertHints 之上再补「证书来源」的说明，给能选自动申请的 8 个协议（vless / vmess 不能选）。
func withCertModeHints(in map[string]string) map[string]string {
	out := withCertHints(in)
	out["cert_mode"] = certModeHint
	return out
}

// withRealityHints 给 REALITY 的 dest / server_name / short_id 补说明。
func withRealityHints(in map[string]string) map[string]string {
	// 示例站点取 node-e2e（2026-10-08）在 pdnd 上实测可用的；www.microsoft.com 这类证书链大、
	// 单条握手记录很大的站点不当示例。
	in["reality_settings.dest"] = "借用握手的真实公网站点，域名:端口，例如 www.apple.com:443；dest 需支持 TLS 1.3 + X25519。不能填 IP、localhost 或内网域名。"
	in["reality_settings.server_name"] = "可填多个，用逗号分隔；每个用户的订阅按固定规则分到其中一个，分散特征。"
	in["reality_settings.short_id"] = "必填，可填多个（逗号分隔），每个不超过 16 位十六进制；每个用户的订阅分到其中一个。"
	return in
}

// withTLSSettingsTypes 给普通 TLS 的「跳过证书校验」标布尔（SNI 是字符串，不用标）。
func withTLSSettingsTypes(in map[string]string) map[string]string {
	in["tls_settings.allow_insecure"] = "boolean"
	return in
}

// withRealityListTypes 把 REALITY 的 server_name / short_id 标成 list：表单按
// 逗号分隔录入，一个值时存成字符串（与 xboard 同形），多个时存成数组。
// 翻译层（applyKernelShapeFixups）两种形状都认。
func withRealityListTypes(in map[string]string) map[string]string {
	in["reality_settings.server_name"] = "list"
	in["reality_settings.short_id"] = "list"
	return in
}
