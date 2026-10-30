//go:build !slim

package certs

import (
	"github.com/go-acme/lego/v5/challenge"
	"github.com/go-acme/lego/v5/providers/dns/azuredns"
	"github.com/go-acme/lego/v5/providers/dns/gcloud"
	"github.com/go-acme/lego/v5/providers/dns/huaweicloud"
	"github.com/go-acme/lego/v5/providers/dns/linode"
	"github.com/go-acme/lego/v5/providers/dns/route53"
)

// heavyDNSProviders 是缺省构建里带大体积 SDK 的五家托管商的实现。发布的主制品用缺省构建，功能是全的；
// 瘦身构建见 dnsvendors_slim.go。
var heavyDNSProviders = map[string]func() (challenge.Provider, error){
	"azuredns":    dnsCtor(azuredns.NewDNSProvider),
	"gcloud":      dnsCtor(gcloud.NewDNSProvider),
	"huaweicloud": dnsCtor(huaweicloud.NewDNSProvider),
	"linode":      dnsCtor(linode.NewDNSProvider),
	"route53":     dnsCtor(route53.NewDNSProvider),
}

// slimBuild 报告这个二进制是不是瘦身构建。
const slimBuild = false
