package protocol

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"github.com/aegispanel/nodeapi/protocols"
)

// 预留协议（用户 2026-11-14 定：hy3、fless、fraw 各占一个协议名）：面板先有表单、能存草稿，
// 节点端（pdnd）还没实现，不进可下发名单、不能上线、订阅不出。协议名单在 nodeapi/protocols
// 的 status=reserved 项；pdnd 实现后把那一项改成 stable、把这里的 schema 挪进 stableSchemas，
// 补上严格校验与内核翻译即转正。这里的校验只查字段名、取值范围与类型，不查组合是否连得通。

// reservedTypes 是预留协议名单，来自 nodeapi/protocols（reserved_test.go 检查与 reservedSchemas 一致）。
var reservedTypes = protocols.ReservedNames()

// StatusReserved 是预留协议 schema 的 Status。
const StatusReserved = protocols.StatusReserved

const reservedNote = "预留协议：节点端还没实现，只能保存草稿，不能上线，订阅也不会下发。参数按目前的设计先占位，节点端实现后照常可用。"

// IsReserved 报告协议是不是预留协议（节点端未实现，不能上线）。
func IsReserved(nodeType string) bool {
	return slices.Contains(reservedTypes, CanonicalType(nodeType))
}

// ReservedSchemas 返回预留协议的 schema（带表单元数据），按 node_type 排序。
func ReservedSchemas() []Schema {
	return withForms(reservedSchemas())
}

func reservedSchemas() []Schema {
	certEnums := []string{"self", "acme", "file"}
	out := []Schema{
		{NodeType: "hy3", Version: 1, Status: StatusReserved,
			AllowedProperties: []string{"network", "hy3_mode", "cert_mode", "cert_path", "key_path",
				"obfs.type", "obfs.password", "ignore_client_bandwidth", "bandwidth.up", "bandwidth.down", "udp_timeout",
				"hop_ports", "hop_interval", "bandwidth_cap_mbps", "adaptive_brutal", "hy3_caps",
				"tls_settings.server_name", "tls_settings.allow_insecure"},
			Enums: map[string][]string{"network": {"udp"}, "hy3_mode": {"turbo", "masque", "auto"},
				"cert_mode": certEnums, "obfs.type": {"salamander", "obfs2"}},
			PropertyTypes: map[string]string{
				"ignore_client_bandwidth": "boolean", "adaptive_brutal": "boolean", "bandwidth_cap_mbps": "number",
				"bandwidth.up": "number", "bandwidth.down": "number", "tls_settings.allow_insecure": "boolean"},
			SensitiveProperties: []string{"obfs.password"},
			Hints: withCertModeHints(map[string]string{
				"hy3_mode": "turbo：HY3 能力协商（缺省）；masque：只接标准 RFC 9298 CONNECT-UDP，可过 CDN 与企业 HTTP/3 网关；auto：两种都接。masque 与 auto 不能配混淆。",
				"hy3_caps": "HY3 能力（逗号分隔）：fec 纠错、mp 多路径、portpool 每用户跳跃端口（要先填端口跳跃范围）、tcp-fallback 同端口再听 TCP、adaptive-cc 自适应 Brutal。",
			})},
		{NodeType: "fless", Version: 1, Status: StatusReserved,
			AllowedProperties: []string{"network", "reality_settings.dest", "reality_settings.server_name",
				"reality_settings.private_key", "reality_settings.public_key", "reality_settings.short_id",
				"carrier", "ftps_mode", "fragment", "topology", "downlink.address", "downlink.server_name", "downlink.carrier"},
			Enums: map[string][]string{"network": {"tcp"}, "carrier": {"ftps", "webdav", "direct"},
				"ftps_mode": {"implicit", "explicit"}, "topology": {"standard", "asymmetric"}, "downlink.carrier": {"webdav", "direct"}},
			PropertyTypes:       withRealityListTypes(map[string]string{"fragment": "boolean"}),
			SensitiveProperties: []string{"private_key"},
			Hints: withRealityHints(map[string]string{
				"network":              "Fless 固定走 TCP，端口建议 443。",
				"carrier":              "REALITY 里面的业务外壳：ftps 模拟 FTPS 文件传输，webdav 模拟网盘，direct 不加外壳、最快。",
				"ftps_mode":            "FTPS 外壳的握手方式：隐式（缺省）一连上就进加密会话；显式先发 AUTH TLS，只在特殊中转兼容时用。",
				"fragment":             "客户端把握手首包拆成几小段发送，躲开按单包匹配的识别；只影响客户端，节点不用改。",
				"topology":             "standard：上下行同一个地址；asymmetric：上行连本节点，下行连下面填的另一个地址（也走 REALITY 443），两条连接用各自的凭证，抓包关联不起来。",
				"downlink.address":     "上下行分离时下行的地址，主机:端口，例如 203.0.113.9:443。",
				"downlink.server_name": "下行借用的 SNI，留空沿用上行的。",
				"downlink.carrier":     "下行的外壳，大流量建议 webdav 或 direct。",
			})},
		{NodeType: "fraw", Version: 1, Status: StatusReserved,
			AllowedProperties: []string{"network"},
			Enums:             map[string][]string{"network": {"tcp", "udp"}},
			Hints:             map[string]string{"network": "承载方式，客户端要选同一种。其余参数待协议定稿后补上。"}},
	}
	for i := range out {
		out[i] = withDNSChallenge(out[i])
	}
	sort.Slice(out, func(a, b int) bool { return out[a].NodeType < out[b].NodeType })
	return out
}

var reservedForms = map[string]formSpec{
	"hy3": {
		note: reservedNote + "HY3 是我们自己的 QUIC 协议，只下发给我们的客户端。",
		fields: appendAll(nil,
			[]FormField{
				{Path: "network", Label: "传输方式", Default: "udp"},
				{Path: "hy3_mode", Label: "工作模式", Default: "turbo", OptionLabels: map[string]string{"turbo": "turbo · 能力协商", "masque": "masque · 标准 CONNECT-UDP", "auto": "auto · 两种都接"}},
			},
			certModeFields(nil),
			[]FormField{
				{Path: "obfs.type", Label: "混淆类型", OptionLabels: map[string]string{"": "不混淆"}},
				{Path: "obfs.password", Label: "混淆密码", ShowIf: showObfsPassword},
				{Path: "ignore_client_bandwidth", Label: "强制 BBR（忽略客户端带宽）", Default: false},
				{Path: "bandwidth.up", Label: "上行带宽（Mbps）", Placeholder: "留空不限", ShowIf: showHy2Bandwidth},
				{Path: "bandwidth.down", Label: "下行带宽（Mbps）", Placeholder: "留空不限", ShowIf: showHy2Bandwidth},
				{Path: "bandwidth_cap_mbps", Label: "客户端带宽上限（Mbps）", Placeholder: "留空按节点带宽", ShowIf: showHy2Bandwidth},
				{Path: "adaptive_brutal", Label: "自适应 Brutal", Default: false, ShowIf: showHy2Bandwidth},
				{Path: "hy3_caps", Label: "HY3 能力", Placeholder: "如 fec,mp,portpool"},
				{Path: "hop_ports", Label: "端口跳跃范围", Advanced: true, Placeholder: "例如 20000-20050"},
				{Path: "hop_interval", Label: "跳跃时间间隔", Advanced: true, Placeholder: "例如 30s"},
				{Path: "udp_timeout", Label: "UDP 超时", Advanced: true, Placeholder: "留空按 5m"},
			},
			clientTLSFieldsForCertMode(nil),
		),
		hints: map[string]string{
			"network":                     udpFixedHint,
			"bandwidth_cap_mbps":          "每个用户的带宽总上限（Mbps）：客户端填得再高也按这个值发。留空按节点上行带宽。",
			"adaptive_brutal":             "按实测延迟自动调 Brutal 速率：队列堆积时降速、稳定后逐步加回；与强制 BBR 互斥。",
			"tls_settings.server_name":    "只进订阅，告诉客户端握手用的域名。",
			"tls_settings.allow_insecure": "只进订阅；手填自签证书时才打开，自动申请的证书不需要。",
		},
	},
	"fless": {
		note: reservedNote + "Fless 走 TCP 443 + REALITY，借用大厂站点握手、不用域名和证书。",
		fields: appendAll(nil,
			[]FormField{{Path: "network", Label: "传输方式", Default: "tcp"}},
			realityFieldsIf(nil),
			[]FormField{
				{Path: "carrier", Label: "业务外壳", Default: "ftps", OptionLabels: map[string]string{"ftps": "ftps · FTPS 文件传输", "webdav": "webdav · 网盘", "direct": "direct · 不加外壳"}},
				{Path: "ftps_mode", Label: "FTPS 模式", Default: "implicit", ShowIf: map[string][]string{"carrier": {"ftps"}}, OptionLabels: map[string]string{"implicit": "隐式", "explicit": "显式"}},
				{Path: "fragment", Label: "握手首包分段", Default: false},
				{Path: "topology", Label: "上下行", Default: "standard", OptionLabels: map[string]string{"standard": "同一地址", "asymmetric": "上下行分离（两个地址）"}},
				{Path: "downlink.address", Label: "下行地址", ShowIf: showAsymmetric, Placeholder: "203.0.113.9:443"},
				{Path: "downlink.server_name", Label: "下行 SNI", ShowIf: showAsymmetric, Placeholder: "留空沿用上行"},
				{Path: "downlink.carrier", Label: "下行外壳", ShowIf: showAsymmetric, OptionLabels: map[string]string{"": "沿用上行"}},
			},
		),
	},
	"fraw": {
		note:   reservedNote + "参数待协议定稿后补齐。",
		fields: []FormField{{Path: "network", Label: "传输方式", Default: "tcp"}},
	},
}

var showAsymmetric = map[string][]string{"topology": {"asymmetric"}}

// validateReserved 是预留协议的写入校验：字段名在 AllowedProperties 里、枚举取值合法、
// 类型对得上。预留协议只能存草稿，不查必填与组合；转正时换成逐协议的严格校验。
func validateReserved(nodeType string, stored map[string]any) (int, map[string]string) {
	fields := map[string]string{}
	var schema Schema
	for _, s := range reservedSchemas() {
		if s.NodeType == nodeType {
			schema = s
		}
	}
	flat := map[string]any{}
	flattenDotted("", stored, schema.PropertyTypes, flat)
	for path, value := range flat {
		key := "protocol_config." + path
		if !slices.Contains(schema.AllowedProperties, path) {
			fields[key] = "不支持的字段"
			continue
		}
		switch schema.PropertyTypes[path] {
		case "boolean":
			if _, ok := value.(bool); !ok {
				fields[key] = "必须是 true 或 false"
			}
			continue
		case "number":
			if _, ok := value.(float64); !ok {
				fields[key] = "必须是数字"
			}
			continue
		case "json":
			continue
		case "list":
			if !stringOrStrings(value) {
				fields[key] = "必须是字符串或字符串数组"
			}
			continue
		}
		text, ok := value.(string)
		if !ok {
			fields[key] = "必须是字符串"
			continue
		}
		if enums := schema.Enums[path]; enums != nil && text != "" && !slices.Contains(enums, text) {
			fields[key] = "取值只能是 " + strings.Join(enums, "、")
		}
	}
	if nodeType == "hy3" {
		if caps, _ := flat["hy3_caps"].(string); caps != "" {
			if problem := hy3CapsProblem(caps); problem != "" {
				fields["protocol_config.hy3_caps"] = problem
			}
		}
		if mode, _ := flat["hy3_mode"].(string); (mode == "masque" || mode == "auto") && flat["obfs.type"] != nil && flat["obfs.type"] != "" {
			fields["protocol_config.hy3_mode"] = "masque 与 auto 模式不能配混淆：标准 MASQUE 客户端不会混淆"
		}
	}
	if len(fields) > 0 {
		return 0, fields
	}
	return schemaVersion, fields
}

// flattenDotted 把嵌套对象摊成点号路径；PropertyTypes 标成 json 的路径整个保留不再展开。
func flattenDotted(prefix string, in map[string]any, types map[string]string, out map[string]any) {
	for k, v := range in {
		path := k
		if prefix != "" {
			path = prefix + "." + k
		}
		if child, ok := v.(map[string]any); ok && types[path] != "json" {
			flattenDotted(path, child, types, out)
			continue
		}
		out[path] = v
	}
}

func stringOrStrings(v any) bool {
	switch t := v.(type) {
	case string:
		return true
	case []any:
		for _, item := range t {
			if _, ok := item.(string); !ok {
				return false
			}
		}
		return true
	}
	return false
}

// validateReservedRaw 是 validateForm 里预留协议的分支（原始输入已过大小与重复键检查）。
func validateReservedRaw(nodeType string, raw json.RawMessage) (int, map[string]string) {
	var stored map[string]any
	if err := json.Unmarshal(raw, &stored); err != nil || stored == nil {
		return 0, map[string]string{"protocol_config": "协议配置必须是 JSON 对象"}
	}
	return validateReserved(nodeType, stored)
}
