package outbound

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/aegispanel/nodeagent/core"
	M "github.com/sagernet/sing/common/metadata"
)

// PublicOnlyKey 是出站 settings 里「连上游只连公网」的键（面板给链式组的外部落地下发 true）。
// 与 send_through 一样由 kernel.Build 读走、在交给出站构造之前去掉：出站连自己上游的拨号器换成 PublicDialer，
// TCP 与 UDP 都按解析后的真实 IP 预检，回环、私网、本机地址一律拒绝（口径同 core.DialPublic）。
const PublicOnlyKey = "public_only"

// errPublicOnlyPacket 是只连公网的拨号器被要求直接开 UDP socket：拿不到目标地址做预检，不放行。
var errPublicOnlyPacket = errors.New("只连公网的上游拨号器不支持直接收发 UDP 包")

// PublicOnly 读 settings 的 public_only：没给或 null 为 false，只收布尔值。
func PublicOnly(settings map[string]any) (bool, error) {
	raw, ok := settings[PublicOnlyKey]
	if !ok || raw == nil {
		return false, nil
	}
	b, ok := raw.(bool)
	if !ok {
		return false, fmt.Errorf("public_only 必须是 true 或 false")
	}
	return b, nil
}

// publicDialer 是只连公网的上游拨号器：拨号走 Direct 的解析与源 IP，每个地址经 core.DialPublic 预检。
type publicDialer struct{ d *Direct }

// PublicDialer 把 direct 拨号器包成只连公网的版本；d 必须是 *Direct（kernel 里共用的 direct 或绑了源 IP 的那个）。
func PublicDialer(d Dialer) (Dialer, error) {
	direct, ok := d.(*Direct)
	if !ok {
		return nil, fmt.Errorf("只连公网要以 direct 为底层拨号器，实际是 %T", d)
	}
	return publicDialer{d: direct}, nil
}

func (p publicDialer) DialContext(ctx context.Context, network string, dest M.Socksaddr) (net.Conn, error) {
	return p.d.dialPublic(ctx, network, dest)
}

func (p publicDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errPublicOnlyPacket
}

// dialPublic 按 network（tcp / udp）逐个解析出的地址经 core.DialPublic 拨号：只连公网、不连本机。
func (d *Direct) dialPublic(ctx context.Context, network string, dest M.Socksaddr) (net.Conn, error) {
	return d.dialVia(ctx, network, dest, false, func(ctx context.Context, dialer *net.Dialer, network, address string) (net.Conn, error) {
		return core.DialPublic(ctx, *dialer, network, address)
	})
}
