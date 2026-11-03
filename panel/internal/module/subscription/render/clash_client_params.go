package render

import "strconv"

// 客户端专属参数（面板 protocol/client_params.go 定义，键都以 client_ 开头）：
// 节点端不读，只在这里翻成 mihomo 的字段。键名两边一一对应，取值范围由面板保存时校验过。
var clashClientParams = map[string][]clashClientParam{
	"hysteria2": {{"client_bbr_profile", "bbr-profile", paramString}},
	"tuic": {
		{"client_udp_relay_mode", "udp-relay-mode", paramString},
		{"client_reduce_rtt", "reduce-rtt", paramBool},
	},
	"anytls": {
		{"client_idle_session_check_interval", "idle-session-check-interval", paramInt},
		{"client_idle_session_timeout", "idle-session-timeout", paramInt},
		{"client_min_idle_session", "min-idle-session", paramInt},
	},
	"mieru": {
		{"client_multiplexing", "multiplexing", paramString},
		{"client_handshake_mode", "handshake-mode", paramString},
	},
}

type clashParamKind int

const (
	paramString clashParamKind = iota
	paramBool
	paramInt
)

type clashClientParam struct {
	cfgKey, clashKey string
	kind             clashParamKind
}

// setClashClientParams 把配置里填了的客户端参数写进代理；没填的不写，交给客户端默认值。
func setClashClientParams(p map[string]any, nodeType string, cfg map[string]any) {
	for _, cp := range clashClientParams[nodeType] {
		raw, ok := cfg[cp.cfgKey]
		if !ok {
			continue
		}
		switch cp.kind {
		case paramString:
			if s, _ := raw.(string); s != "" {
				p[cp.clashKey] = s
			}
		case paramBool:
			if b, isBool := raw.(bool); isBool && b {
				p[cp.clashKey] = true
			}
		case paramInt:
			if f, isNum := raw.(float64); isNum {
				p[cp.clashKey] = int(f)
			}
		}
	}
}

// setSingboxAnyTLSIdle 把 AnyTLS 的空闲会话参数写进 sing-box 出站（时长字段是带单位的字符串）。
func setSingboxAnyTLSIdle(o map[string]any, cfg map[string]any) {
	for key, field := range map[string]string{
		"client_idle_session_check_interval": "idle_session_check_interval",
		"client_idle_session_timeout":        "idle_session_timeout",
	} {
		if f, ok := cfg[key].(float64); ok {
			o[field] = strconv.Itoa(int(f)) + "s"
		}
	}
	if f, ok := cfg["client_min_idle_session"].(float64); ok {
		o["min_idle_session"] = int(f)
	}
}
