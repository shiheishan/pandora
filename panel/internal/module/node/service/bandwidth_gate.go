package service

import (
	"encoding/json"

	"github.com/aegispanel/aegis/internal/module/node/protocol"
)

// FeatureBandwidthLimit 是节点端认配置文档顶层 bandwidth_limit_mbps（节点总带宽，批 2b）的能力名，
// 与 pdnd `panel/types.go` 同值。旧节点端非严格入站会忽略它（照旧不限），fless / fraw 严格入站会整份拒收，所以设门。
const FeatureBandwidthLimit = "bandwidth_limit_v1"

// nodeBandwidthUnsupportedMsg 是服务器不支持节点总带宽时给后台看的原因。
const nodeBandwidthUnsupportedMsg = "这台服务器的节点端版本不支持「节点总带宽上限」（要求服务器上所有在线机器都升级到支持它的版本）"

// docUsesBandwidthLimit 报告配置文档顶层有没有设节点总带宽（下发前设门用）。解析不了按没有算。
func docUsesBandwidthLimit(doc []byte) bool {
	var probe map[string]json.RawMessage
	if json.Unmarshal(doc, &probe) != nil {
		return false
	}
	raw, ok := probe[protocol.BandwidthLimitKey]
	return ok && string(raw) != "null"
}
