package main

import (
	"errors"
	"net"
	"strconv"

	"github.com/aegispanel/nodeagent/clientcore/hostnet"
	"github.com/sagernet/sing/common/control"
)

// boundNetwork 把核心到节点的全部 socket（TCP、UDP、Fraw 的 ICE）绑到一块物理网卡。
// 宿主开 TUN 时默认路由归 TUN，不绑就会被抓回 TUN 形成回环（Windows IP_UNICAST_IF，
// Linux SO_BINDTODEVICE，macOS IP_BOUND_IF，均由 sing control 实现）。
// 域名经系统解析器解析：宿主的 TUN 若用 fake-ip 会解析出假地址，所以节点地址应当是 IP
// （Pandora 订阅即如此）；Android 不用这里，由宿主注入 protect。
type boundNetwork struct {
	*hostnet.Network
	name string
}

// newBoundNetwork 接受网卡名或序号（宿主从路由表拿到的是序号，Windows 网卡名还可能是本地化文字），
// 或 auto（每个 socket 现取物理出口网卡，见 uplink.go）。
func newBoundNetwork(name string) (*boundNetwork, error) {
	if name == autoInterface {
		return newAutoNetwork()
	}
	var iface *net.Interface
	var err error
	if index, convErr := strconv.Atoi(name); convErr == nil && index > 0 {
		iface, err = net.InterfaceByIndex(index)
	} else {
		iface, err = net.InterfaceByName(name)
	}
	if err != nil {
		return nil, errors.New("绑定的网卡不存在")
	}
	if iface.Flags&net.FlagUp == 0 {
		return nil, errors.New("绑定的网卡没有启用")
	}
	finder := control.NewDefaultInterfaceFinder()
	if err := finder.Update(); err != nil {
		return nil, errors.New("读取网卡列表失败")
	}
	bound := iface.Name
	return &boundNetwork{
		Network: &hostnet.Network{
			Control:   control.BindToInterface(finder, bound, iface.Index),
			Interface: func(name string) bool { return name == bound },
		},
		name: bound,
	}, nil
}
