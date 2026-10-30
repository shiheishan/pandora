package main

import (
	"encoding/json"
	"io"

	"github.com/aegispanel/nodeagent/certs"
)

// buildInfo 是 --build-info 的输出：版本、构建风味，以及这份二进制能用的 DNS-01 托管商。
// 发布脚本、CI 和运维用它确认手里的是完整版还是瘦身版（go build -tags slim），不必跑起来看日志。
type buildInfo struct {
	Version      string   `json:"version"`
	Build        string   `json:"build"`
	DNSProviders []string `json:"dns_providers"`
}

func currentBuildInfo() buildInfo {
	flavor := "full"
	if certs.SlimBuild() {
		flavor = "slim"
	}
	return buildInfo{Version: buildVersion, Build: flavor, DNSProviders: certs.DNSProviderNames()}
}

// slimLogFields 是瘦身构建要在启动日志里多带的字段；完整版不加，日志格式与之前一致。
func slimLogFields() []any {
	if certs.SlimBuild() {
		return []any{"build", "slim"}
	}
	return nil
}

// printBuildInfo 把 buildInfo 写成单行 JSON（便于脚本 grep）。
func printBuildInfo(w io.Writer) error {
	return json.NewEncoder(w).Encode(currentBuildInfo())
}
