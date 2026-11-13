// Package hy3client 是 HY3 的参考客户端：节点端的端到端测试、pandora-hy3-probe
// 验收命令用它，专属客户端的内核照它接入（线格式与编解码都在上一级 hy3wire）。
//
// 只用 quic-go 与 http3 的公开接口，不依赖 sing-quic：节点端生产代码不许链它
// （见 pdnd-build-boundary 规则）。HY2 的线格式（认证、TCP 请求、UDP 消息）照
// apernet/hysteria 的协议文档写。
package hy3client

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/aegispanel/nodeagent/hy3wire"
	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
)

// HY2 认证（apernet/hysteria core/internal/protocol/http.go）。
const (
	authHost        = "hysteria"
	authPath        = "/auth"
	headerAuth      = "Hysteria-Auth"
	headerCCRX      = "Hysteria-CC-RX"
	headerPadding   = "Hysteria-Padding"
	headerUDP       = "Hysteria-UDP"
	statusAuthOK    = 233
	handshakeExpiry = 15 * time.Second
)

// Options 是一次连接的参数。
type Options struct {
	// Server 是 host:port。
	Server   string
	Password string
	// Obfs2Password 非空时整条连接走 obfs2（节点要配 obfs.type=obfs2）。
	Obfs2Password string
	TLS           *tls.Config
	// Caps 是客户端声明的 HY3 能力；0 表示当成普通 HY2 客户端。
	Caps hy3wire.Capability
	// RxBPS 是客户端声明的下行带宽（bps），0 让服务端用 BBR。
	RxBPS uint64
	// PacketConn 给测试与回落路径换底层连接；nil 时按 Server 新开 UDP socket。
	PacketConn net.PacketConn
	// RemoteAddr 与 PacketConn 一起给：底层连接上对端的地址。
	RemoteAddr net.Addr
	// ExtraHeaders 附在认证请求上（各能力的参数，如 Hysteria-FEC、Hysteria-Join）。
	ExtraHeaders http.Header
}

// Client 是一条已认证的 HY3 连接。
type Client struct {
	conn *quic.Conn
	h3   *http3.ClientConn
	pc   net.PacketConn
	// ownPC 为真时 Close 连底层连接一起关。
	ownPC bool
	// Caps 是服务端回的生效能力（交集）。
	Caps hy3wire.Capability
	// AuthHeader 是服务端认证响应的完整头，各能力从这里取参数。
	AuthHeader http.Header
	udpEnabled bool

	udpMu      sync.Mutex
	udpNextID  uint32
	udpByID    map[uint32]*UDPSession
	recvOnce   sync.Once
	closedOnce sync.Once
}

// ErrAuthFailed 表示服务端没回 233（口令不对时服务端按伪装站点回 404）。
var ErrAuthFailed = errors.New("hy3: authentication failed")

// Dial 建一条连接并完成认证。
func Dial(ctx context.Context, opts Options) (*Client, error) {
	pc, remote, own, err := openPacketConn(opts)
	if err != nil {
		return nil, err
	}
	conn, err := dialQUIC(ctx, pc, remote, opts.TLS)
	if err != nil {
		if own {
			_ = pc.Close()
		}
		return nil, err
	}
	c := &Client{conn: conn, pc: pc, ownPC: own, udpByID: make(map[uint32]*UDPSession)}
	c.h3 = (&http3.Transport{}).NewClientConn(conn)
	if err := c.authenticate(ctx, opts); err != nil {
		_ = c.Close()
		return nil, err
	}
	return c, nil
}

func openPacketConn(opts Options) (net.PacketConn, net.Addr, bool, error) {
	pc, remote, own := opts.PacketConn, opts.RemoteAddr, false
	if pc == nil {
		addr, err := net.ResolveUDPAddr("udp", opts.Server)
		if err != nil {
			return nil, nil, false, err
		}
		udp, err := net.ListenUDP("udp", nil)
		if err != nil {
			return nil, nil, false, err
		}
		pc, remote, own = udp, addr, true
	}
	if opts.Obfs2Password != "" {
		obfs, err := hy3wire.NewObfs2(opts.Obfs2Password)
		if err != nil {
			if own {
				_ = pc.Close()
			}
			return nil, nil, false, err
		}
		pc = hy3wire.NewObfs2Conn(pc, obfs, nil)
	}
	return pc, remote, own, nil
}

func dialQUIC(ctx context.Context, pc net.PacketConn, remote net.Addr, base *tls.Config) (*quic.Conn, error) {
	tlsConf := base.Clone()
	if len(tlsConf.NextProtos) == 0 {
		tlsConf.NextProtos = []string{http3.NextProtoH3}
	}
	return quic.Dial(ctx, pc, remote, tlsConf, &quic.Config{
		EnableDatagrams: true,
		MaxIdleTimeout:  30 * time.Second,
		KeepAlivePeriod: 10 * time.Second,
	})
}

func (c *Client) authenticate(ctx context.Context, opts Options) error {
	req := &http.Request{
		Method: http.MethodPost,
		URL:    &url.URL{Scheme: "https", Host: authHost, Path: authPath},
		Header: make(http.Header),
	}
	req.Header.Set(headerAuth, opts.Password)
	req.Header.Set(headerCCRX, strconv.FormatUint(opts.RxBPS, 10))
	req.Header.Set(headerPadding, "0")
	if opts.Caps != 0 {
		req.Header.Set(hy3wire.HeaderCaps, opts.Caps.String())
	}
	for key, values := range opts.ExtraHeaders {
		req.Header[key] = values
	}
	ctx, cancel := context.WithTimeout(ctx, handshakeExpiry)
	defer cancel()
	resp, err := c.h3.RoundTrip(req.WithContext(ctx))
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != statusAuthOK {
		return fmt.Errorf("%w: status %d", ErrAuthFailed, resp.StatusCode)
	}
	c.AuthHeader = resp.Header
	c.Caps = hy3wire.ParseCaps(resp.Header.Get(hy3wire.HeaderCaps))
	c.udpEnabled, _ = strconv.ParseBool(resp.Header.Get(headerUDP))
	return nil
}

// QUIC 返回底层连接，给测试看统计与关连接用。
func (c *Client) QUIC() *quic.Conn { return c.conn }

// Close 关连接（底层连接是自己开的就一起关）。
func (c *Client) Close() error {
	c.closedOnce.Do(func() {
		_ = c.conn.CloseWithError(0, "")
		if c.ownPC {
			_ = c.pc.Close()
		}
	})
	return nil
}
