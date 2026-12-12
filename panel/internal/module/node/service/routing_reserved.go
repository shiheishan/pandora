package service

import (
	"encoding/json"
	"fmt"
)

// publicOnlyKey 是面板内部下发的出站键：只给链式组的外部落地加（chain_config.go chainExternalDelivered），
// 节点端（pdnd outbound.PublicOnlyKey）对所有代理出站都会解析它。普通出站的 settings 是自由格式，
// 若允许管理员手填：旧节点端静默忽略（以为限了公网其实没限），新节点端遇到非布尔值会拒掉整份路由配置。
// 所以普通出站写入时拒收，下发时也去掉库里可能已有的（这个键在节点端认它之前就能存进去）。
const publicOnlyKey = "public_only"

// rejectReservedOutboundKeys 拒收普通出站 settings 里面板保留的键。
func rejectReservedOutboundKeys(tag string, settings json.RawMessage) error {
	var m map[string]json.RawMessage
	if json.Unmarshal(settings, &m) != nil {
		return nil // 形状由 settingsObject 把过
	}
	if _, ok := m[publicOnlyKey]; ok {
		return fmt.Errorf("出站 %s 的 settings 不能带 %s（这是面板给链式外部落地自动加的）", tag, publicOnlyKey)
	}
	return nil
}

// stripReservedOutboundKeys 下发普通出站前去掉保留键（兼容早先已存进库的）。
func stripReservedOutboundKeys(settings map[string]any) {
	delete(settings, publicOnlyKey)
}
