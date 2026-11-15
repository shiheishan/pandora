// Package clientcore 将统一出站接到本地认证 SOCKS5，不接管 TUN、DNS 或系统代理。
package clientcore

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"slices"

	"github.com/aegispanel/nodeagent/internal/jsoncheck"
	"github.com/aegispanel/nodeagent/outbound"
)

const MaxNodes = 128

// Config 是中立启动配置；外部格式应先转换，不能直接透传全部配置。
type Config struct {
	Version int    `json:"version"`
	Nodes   []Node `json:"nodes"`
}

type Node struct {
	Name     string         `json:"name"`
	Type     string         `json:"type"`
	Listen   string         `json:"listen"`
	Username string         `json:"username"`
	Password string         `json:"password"`
	Settings map[string]any `json:"settings"`
}

// Decode 限制配置大小，拒绝未知顶层字段及多份 JSON。
func Decode(r io.Reader) (Config, error) {
	var cfg Config
	b, err := io.ReadAll(io.LimitReader(r, (1<<20)+1))
	if err != nil || len(b) > 1<<20 {
		return cfg, errors.New("客户端配置读取失败或超过 1 MiB")
	}
	if err := jsoncheck.Object(b); err != nil {
		return cfg, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	d.UseNumber()
	if err := d.Decode(&cfg); err != nil {
		return cfg, errors.New("客户端配置字段或类型错误")
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return cfg, errors.New("客户端配置必须是单个 JSON 对象")
	}
	if err := cfg.validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.Version != 1 {
		return errors.New("客户端配置 version 必须为 1")
	}
	if len(c.Nodes) == 0 || len(c.Nodes) > MaxNodes {
		return errors.New("客户端节点数必须为 1–128")
	}
	names := map[string]bool{}
	for _, n := range c.Nodes {
		if n.Name == "" || len(n.Name) > 256 || names[n.Name] {
			return errors.New("客户端节点名为空、重复或过长")
		}
		names[n.Name] = true
		if !slices.Contains(SupportedTypes(), n.Type) {
			return errors.New("客户端出站类型不支持")
		}
		a, err := netip.ParseAddrPort(n.Listen)
		if err != nil || !a.Addr().IsLoopback() {
			return errors.New("本地监听必须为回环 IP 与端口")
		}
		// 0 只用于内嵌调用/测试分配端口；桌面 sidecar 应传固定的已分配端口。
		if len(n.Username) < 16 || len(n.Username) > 255 || len(n.Password) < 16 || len(n.Password) > 255 {
			return errors.New("本地 SOCKS5 用户名与密码需为 16–255 字节的随机凭据")
		}
		var settingsErr error
		switch n.Type {
		case "hy3":
			settingsErr = outbound.ValidateHY3Settings(n.Settings)
		case "fless":
			settingsErr = outbound.ValidateFlessSettings(n.Settings)
		case "fraw":
			settingsErr = outbound.ValidateFrawSettings(n.Settings)
		}
		if settingsErr != nil {
			return settingsErr
		}
	}
	return nil
}

// Options 注入全部上游网络能力；移动端须提供 protect，TUN 模式须提供绕行策略。
type Options struct {
	Dialer outbound.Dialer
	// OnDiagnostic 可被并发调用；回调应及时返回，不能打印原始错误或配置。
	OnDiagnostic func(Diagnostic)
}

// SupportedFeatures 由协议实现提供，不将平台可用性或远端协商结果混入构建声明。
func SupportedFeatures() map[string][]string {
	features := make(map[string][]string)
	for _, typ := range SupportedTypes() {
		switch typ {
		case "hy3":
			features[typ] = outbound.HY3Features()
		case "fless":
			features[typ] = outbound.FlessFeatures()
		case "fraw":
			features[typ] = outbound.FrawFeatures()
		}
	}
	return features
}

// SupportedTypes 只公布已接入此入口且在实际出站注册表中的协议，不混入服务端入站能力。
func SupportedTypes() []string {
	var types []string
	for _, typ := range outbound.Types() {
		switch typ {
		case "hy3", "fless", "fraw":
			types = append(types, typ)
		}
	}
	return types
}
