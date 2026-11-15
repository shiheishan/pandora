package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"time"

	"github.com/aegispanel/nodeagent/outbound"
	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/stdnet"
	"github.com/sagernet/sing/common/control"
	M "github.com/sagernet/sing/common/metadata"
)

// boundNetwork 把核心到节点的全部 socket（TCP、UDP、Fraw 的 ICE）绑到一块物理网卡。
// 宿主开 TUN 时默认路由归 TUN，不绑就会被抓回 TUN 形成回环（Windows IP_UNICAST_IF，
// Linux SO_BINDTODEVICE，macOS IP_BOUND_IF，均由 sing control 实现）。
// 域名经系统解析器解析：宿主的 TUN 若用 fake-ip 会解析出假地址，所以节点地址应当是 IP
// （Pandora 订阅即如此）；Android 不用这里，由宿主注入 protect。
type boundNetwork struct {
	name    string
	control control.Func
	timeout time.Duration
}

// newBoundNetwork 接受网卡名或序号（宿主从路由表拿到的是序号，Windows 网卡名还可能是本地化文字）。
func newBoundNetwork(name string) (*boundNetwork, error) {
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
	return &boundNetwork{name: iface.Name, control: control.BindToInterface(finder, iface.Name, iface.Index), timeout: 10 * time.Second}, nil
}

func (b *boundNetwork) dialer() *net.Dialer {
	return &net.Dialer{Timeout: b.timeout, Control: b.control}
}

func (b *boundNetwork) listenConfig() *net.ListenConfig {
	return &net.ListenConfig{Control: b.control}
}

// DialContext 连节点服务器（不做私网拦截：节点地址是订阅给的）。域名按 IPv4 优先逐个试。
func (b *boundNetwork) DialContext(ctx context.Context, network string, dest M.Socksaddr) (net.Conn, error) {
	if dest.IsIP() {
		return b.dialer().DialContext(ctx, network, dest.String())
	}
	addrs, err := outbound.SystemResolver().LookupNetIP(ctx, "ip", dest.Fqdn)
	if err != nil {
		return nil, err
	}
	lastErr := errors.New("没有可用地址")
	for _, addr := range preferIPv4(addrs) {
		conn, err := b.dialer().DialContext(ctx, network, netip.AddrPortFrom(addr, dest.Port).String())
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, fmt.Errorf("连接节点: %w", lastErr)
}

// ListenPacket 给 HY3 这类 UDP 出站：协议族跟目标走，绑到网卡。
func (b *boundNetwork) ListenPacket(ctx context.Context, dest M.Socksaddr) (net.PacketConn, error) {
	network := "udp4"
	if dest.IsIP() && dest.Addr.Is6() && !dest.Addr.Is4In6() {
		network = "udp6"
	}
	return b.listenConfig().ListenPacket(ctx, network, ":0")
}

// FrawNetwork 给 ICE：只暴露这块网卡，它的候选 socket 同样绑定，STUN 与连通性检查都走物理网卡。
func (b *boundNetwork) FrawNetwork() (transport.Net, error) {
	inner, err := stdnet.NewNet()
	if err != nil {
		return nil, err
	}
	return &boundPionNet{Net: inner, bound: b}, nil
}

func preferIPv4(addrs []netip.Addr) []netip.Addr {
	out := make([]netip.Addr, 0, len(addrs))
	for _, a := range addrs {
		if a.Is4() || a.Is4In6() {
			out = append(out, a)
		}
	}
	for _, a := range addrs {
		if !a.Is4() && !a.Is4In6() {
			out = append(out, a)
		}
	}
	return out
}

// boundPionNet 是 pion 的网络抽象：网卡列表只剩绑定的那块，建 socket 的方法都带上绑定。
type boundPionNet struct {
	*stdnet.Net
	bound *boundNetwork
}

var errOtherInterface = errors.New("只允许使用绑定的网卡")

func (n *boundPionNet) Interfaces() ([]*transport.Interface, error) {
	all, err := n.Net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, iface := range all {
		if iface.Name == n.bound.name {
			return []*transport.Interface{iface}, nil
		}
	}
	return nil, errOtherInterface
}

func (n *boundPionNet) InterfaceByIndex(index int) (*transport.Interface, error) {
	iface, err := n.Net.InterfaceByIndex(index)
	if err != nil || iface.Name != n.bound.name {
		return nil, errOtherInterface
	}
	return iface, nil
}

func (n *boundPionNet) InterfaceByName(name string) (*transport.Interface, error) {
	if name != n.bound.name {
		return nil, errOtherInterface
	}
	return n.Net.InterfaceByName(name)
}

func (n *boundPionNet) ListenPacket(network, address string) (net.PacketConn, error) {
	return n.bound.listenConfig().ListenPacket(context.Background(), network, address)
}

func (n *boundPionNet) ListenUDP(network string, locAddr *net.UDPAddr) (transport.UDPConn, error) {
	address := ""
	if locAddr != nil {
		address = locAddr.String()
	}
	pc, err := n.bound.listenConfig().ListenPacket(context.Background(), network, address)
	if err != nil {
		return nil, err
	}
	udp, ok := pc.(*net.UDPConn)
	if !ok {
		_ = pc.Close()
		return nil, errors.New("不是 UDP socket")
	}
	return udp, nil
}

func (n *boundPionNet) Dial(network, address string) (net.Conn, error) {
	return n.bound.dialer().Dial(network, address)
}

func (n *boundPionNet) DialUDP(network string, laddr, raddr *net.UDPAddr) (transport.UDPConn, error) {
	d := n.bound.dialer()
	if laddr != nil {
		d.LocalAddr = laddr
	}
	conn, err := d.Dial(network, raddr.String())
	if err != nil {
		return nil, err
	}
	udp, ok := conn.(*net.UDPConn)
	if !ok {
		_ = conn.Close()
		return nil, errors.New("不是 UDP socket")
	}
	return udp, nil
}

func (n *boundPionNet) DialTCP(network string, laddr, raddr *net.TCPAddr) (transport.TCPConn, error) {
	d := n.bound.dialer()
	if laddr != nil {
		d.LocalAddr = laddr
	}
	conn, err := d.Dial(network, raddr.String())
	if err != nil {
		return nil, err
	}
	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		_ = conn.Close()
		return nil, errors.New("不是 TCP socket")
	}
	return tcp, nil
}

func (n *boundPionNet) ListenTCP(network string, laddr *net.TCPAddr) (transport.TCPListener, error) {
	address := ""
	if laddr != nil {
		address = laddr.String()
	}
	l, err := n.bound.listenConfig().Listen(context.Background(), network, address)
	if err != nil {
		return nil, err
	}
	tl, ok := l.(*net.TCPListener)
	if !ok {
		_ = l.Close()
		return nil, errors.New("不是 TCP 监听")
	}
	return boundTCPListener{tl}, nil
}

type boundTCPListener struct{ *net.TCPListener }

func (l boundTCPListener) AcceptTCP() (transport.TCPConn, error) { return l.TCPListener.AcceptTCP() }

func (n *boundPionNet) CreateDialer(d *net.Dialer) transport.Dialer {
	copied := *d
	copied.Control = n.bound.control
	return n.Net.CreateDialer(&copied)
}

func (n *boundPionNet) CreateListenConfig(lc *net.ListenConfig) transport.ListenConfig {
	copied := *lc
	copied.Control = n.bound.control
	return n.Net.CreateListenConfig(&copied)
}
