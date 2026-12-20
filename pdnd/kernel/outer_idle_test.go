package kernel

import (
	"context"
	"net"
	"testing"
	"time"

	gofrsuuid "github.com/gofrs/uuid/v5"
	mux "github.com/sagernet/sing-mux"
	hy2 "github.com/sagernet/sing-quic/hysteria2"
	tuic "github.com/sagernet/sing-quic/tuic"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/aegispanel/nodeagent/core"
	"github.com/aegispanel/nodeagent/outbound"
)

// quicOuterClient 是 sing-box 用的 sing-quic 客户端：所有 TCP 流与 UDP 会话走同一条 QUIC 连接。
type quicOuterClient interface {
	DialConn(ctx context.Context, destination M.Socksaddr) (net.Conn, error)
	ListenPacket(ctx context.Context) (net.PacketConn, error)
	CloseWithError(err error) error
}

// 上一代排空时关空着的 QUIC 连接：有在途 TCP 流、UDP 会话还在收发的连接不关；都空了满时限
// 才关，客户端下一个请求重连成功。时限按收发间隔留足余量，-race 下也不误判。
func TestCloseIdleOuterQUIC(t *testing.T) {
	for _, tc := range []struct {
		proto, uuid string
		dial        func(port int, password string) (quicOuterClient, error)
	}{
		{"hysteria2", "outer-idle-hy2", func(port int, password string) (quicOuterClient, error) {
			return hy2.NewClient(hy2.ClientOptions{
				Context: context.Background(), Dialer: outbound.NewDirect("test", outbound.StrategyPreferIPv4, nil),
				ServerAddress: M.ParseSocksaddrHostPort("127.0.0.1", uint16(port)),
				Password:      password, TLSConfig: deviceWiringQUICClientTLS(),
			})
		}},
		{"tuic", "6b1f6f2e-2a43-4c38-9f36-6f7f3c0a7401", func(port int, password string) (quicOuterClient, error) {
			parsed, err := gofrsuuid.FromString(password)
			if err != nil {
				return nil, err
			}
			return tuic.NewClient(tuic.ClientOptions{
				Context: context.Background(), Dialer: outbound.NewDirect("test", outbound.StrategyPreferIPv4, nil),
				ServerAddress: M.ParseSocksaddrHostPort("127.0.0.1", uint16(port)),
				TLSConfig:     deviceWiringQUICClientTLS(), UUID: [16]byte(parsed), Password: password,
			})
		}},
	} {
		t.Run(tc.proto, func(t *testing.T) {
			const after = 600 * time.Millisecond
			echo := startLifecycleEcho(t, false)
			_, udpTarget := udpEchoServer(t, 1)
			user := core.User{ID: 7401, UUID: tc.uuid}
			raw := deviceWiringTLSRaw(map[string]any{"network": "udp"})(t)
			c, port, _ := startLifecycleCore(t, lifecycleProto{name: tc.proto, raw: raw}, []core.User{user})
			client, err := tc.dial(port, user.UUID)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = client.CloseWithError(nil) }()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			target := M.SocksaddrFromNet(echo.addr())

			// 一条 TCP 流开着不动：连接不空。
			stream, err := client.DialConn(ctx, target)
			if err != nil {
				t.Fatal(err)
			}
			if err := echoOnce(stream, "held"); err != nil {
				t.Fatal(err)
			}
			time.Sleep(2 * after)
			if n := c.CloseIdleOuter(after); n != 0 {
				t.Fatalf("有在途流的连接被关了 %d 条", n)
			}
			if err := echoOnce(stream, "still-held"); err != nil {
				t.Fatalf("在途的流断了：%v", err)
			}

			// 流关掉、只剩一个一直在收发的 UDP 会话：连接仍不空。
			udp, err := client.ListenPacket(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer udp.Close()
			_ = stream.Close()
			for deadline := time.Now().Add(2 * after); time.Now().Before(deadline); time.Sleep(after / 6) {
				if err := udpEchoOnce(udp, udpTarget, "udp-busy"); err != nil {
					t.Fatal(err)
				}
				if n := c.CloseIdleOuter(after); n != 0 {
					t.Fatalf("UDP 会话还在收发，连接被关了 %d 条", n)
				}
			}

			// UDP 也停下：满时限后关掉，这条连接上的 UDP 会话随之结束。
			time.Sleep(after + after/2)
			if n := c.CloseIdleOuter(after); n != 1 {
				t.Fatalf("空闲满时限后关了 %d 条连接，期望 1", n)
			}
			if err := udpEchoOnce(udp, udpTarget, "after-close"); err == nil {
				t.Fatal("连接已关，旧 UDP 会话仍能收发")
			}
			// 客户端已收到关闭，下一个请求开新连接。
			next, err := client.DialConn(ctx, target)
			if err != nil {
				t.Fatal(err)
			}
			defer next.Close()
			if err := echoOnce(next, "reconnected"); err != nil {
				t.Fatalf("关掉空闲连接后下一个请求失败：%v", err)
			}
			if n := c.CloseIdleOuter(after); n != 0 {
				t.Fatalf("新连接上有在途流，仍被关了 %d 条", n)
			}
		})
	}
}

// checkIdleOuterClosed 是复用一条外层连接的 TCP 客户端走的同一套：开着一条流时连接不关；流关掉、
// 空闲满 after 才关这一条；客户端收到关闭后下一个请求开新连接成功。dial 经客户端开一条到回声服务的流。
func checkIdleOuterClosed(t *testing.T, c *NativeCore, dial func() (net.Conn, error)) {
	t.Helper()
	const after = 600 * time.Millisecond
	stream, err := dial()
	if err != nil {
		t.Fatal(err)
	}
	if err := echoOnce(stream, "held"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * after)
	if n := c.CloseIdleOuter(after); n != 0 {
		t.Fatalf("有在途子流的连接被关了 %d 条", n)
	}
	if err := echoOnce(stream, "still-held"); err != nil {
		t.Fatalf("在途的子流断了：%v", err)
	}
	_ = stream.Close()
	time.Sleep(after + after/2)
	if n := c.CloseIdleOuter(after); n != 1 {
		t.Fatalf("空闲满时限后关了 %d 条连接，期望 1", n)
	}
	// 本机回环上客户端几毫秒内就读到关闭；真实网络里这段是一个单程时延，期间开流会失败。
	time.Sleep(300 * time.Millisecond)
	next, err := dial()
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if err := echoOnce(next, "reconnected"); err != nil {
		t.Fatalf("关掉空闲连接后下一个请求失败：%v", err)
	}
}

// sing-box / mihomo 的 sing-mux 客户端（这里跑在 VLESS 上）：子流都走同一条复用连接。
func TestCloseIdleOuterSingMux(t *testing.T) {
	echo := startLifecycleEcho(t, false)
	user := core.User{ID: 7402, UUID: "5c0e5a43-9d55-4f5e-a3c7-1a0de0f1b3a1"}
	c, port, _ := startLifecycleCore(t, lifecycleProto{name: "vless", raw: map[string]any{"network": "tcp"}}, []core.User{user})
	client, err := mux.NewClient(mux.Options{Protocol: "smux", Dialer: &singMuxTestDialer{dial: func(d M.Socksaddr) (net.Conn, error) {
		return dialSingMuxVLESS(port, user, d)
	}}})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	target := M.SocksaddrFromNet(echo.addr())
	checkIdleOuterClosed(t, c, func() (net.Conn, error) { return client.DialContext(context.Background(), "tcp", target) })
}
