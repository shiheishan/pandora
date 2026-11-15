package main

import (
	"errors"
	"net"
	"strings"

	"github.com/aegispanel/nodeagent/clientcore/hostnet"
	"github.com/sagernet/sing/common/control"
)

// autoInterface 是 --bind-interface 的特殊值：不定死网卡，每建一个 socket 时现取物理出口网卡，
// 换网（网线换 Wi-Fi）后新连接自动走新网卡、进程不用重启；旧连接随旧网卡断开。
// 做法同 mihomo 的 auto-detect-interface。
const autoInterface = "auto"

var errNoUplink = errors.New("没有可用的物理出口网卡")

// uplinkRoute 是一条 IPv4 整段默认路由（0.0.0.0/0）及其所在网卡的情况。
type uplinkRoute struct {
	index  int
	metric uint32 // 路由跃点 + 网卡跃点，Windows 按它选路
	up     bool
	ifType uint32
	text   string // 网卡别名与描述，只用来认虚拟网卡
}

// pickUplink 取已启用、不像虚拟网卡（TUN/VPN 等）的默认路由里跃点合计最小的那块网卡，
// 与 Windows 不开 TUN 时实际选的出口一致。宿主 TUN 的路由在虚拟网卡上，自然被排除。
func pickUplink(routes []uplinkRoute) (int, bool) {
	best, found := uplinkRoute{}, false
	for _, r := range routes {
		if !r.up || looksVirtual(r.ifType, r.text) {
			continue
		}
		if !found || r.metric < best.metric {
			best, found = r, true
		}
	}
	return best.index, found
}

// looksVirtual 与 Windows 客户端判断虚拟网卡的规则一致：类型不是以太网/Wi-Fi/WWAN，
// 或名字带这些词（有的 VPN 网卡类型也报成以太网）。
func looksVirtual(ifType uint32, text string) bool {
	switch ifType {
	case 6, 71, 117, 144:
	default:
		return true
	}
	text = strings.ToLower(text)
	for _, word := range []string{"wintun", "tunnel", "wireguard", "vpn", "meta"} {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}

// physicalUplink 现读路由表取物理出口网卡序号。
func physicalUplink() (int, error) {
	routes, err := defaultRoutes()
	if err != nil {
		return 0, err
	}
	index, ok := pickUplink(routes)
	if !ok {
		return 0, errNoUplink
	}
	return index, nil
}

// newAutoNetwork 每个 socket 都绑到当时的物理出口网卡；此刻没有网络也照常启动，拨号失败到网络回来为止。
// 只在能读路由表的平台上可用（目前是 Windows）。
func newAutoNetwork() (*boundNetwork, error) {
	if _, err := defaultRoutes(); err != nil {
		return nil, err
	}
	pick := func(string, string) (string, int, error) {
		index, err := physicalUplink()
		return "", index, err
	}
	return &boundNetwork{
		Network: &hostnet.Network{
			Control: control.BindToInterfaceFunc(nil, pick),
			Interface: func(name string) bool {
				index, err := physicalUplink()
				if err != nil {
					return false
				}
				iface, err := net.InterfaceByName(name)
				return err == nil && iface.Index == index
			},
		},
		name: autoInterface,
	}, nil
}
