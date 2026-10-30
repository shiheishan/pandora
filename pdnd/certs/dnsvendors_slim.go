//go:build slim

package certs

import "github.com/go-acme/lego/v5/challenge"

// heavyDNSProviders 在瘦身构建（go build -tags slim）里是空表：Route 53、Azure DNS、Google Cloud DNS、
// 华为云、Linode 的 SDK 不链入，二进制与常驻内存都小一截，其余托管商和全部协议功能不变。
// 选了这五家的配置会在节点端被明确拒绝（原因码 dns_config_invalid，文案指向换完整版）。
var heavyDNSProviders = map[string]func() (challenge.Provider, error){}

// slimBuild 报告这个二进制是不是瘦身构建。
const slimBuild = true
