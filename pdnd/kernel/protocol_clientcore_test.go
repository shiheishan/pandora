package kernel

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/clientcore"
	"github.com/aegispanel/nodeagent/clientinput"
	"github.com/aegispanel/nodeagent/internal/streamframe"
	"github.com/aegispanel/nodeagent/outbound"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/protocol/socks"
)

// 经认证回环SOCKS5进入真实统一核心；既有集成测试继续验证目标/FIN/UDP/撤销。
type protocolCoreClient struct {
	runtime *clientcore.Runtime
	node    clientcore.Node
}

func protocolClientCore(t *testing.T, ctx context.Context, typ string, settings map[string]any, dialer outbound.Dialer, formats ...string) *protocolCoreClient {
	t.Helper()
	if len(formats) != 0 {
		nameKey := "name"
		if formats[0] == "sing-box" {
			nameKey = "tag"
		}
		wire, err := json.Marshal(map[string]any{nameKey: "public-core-fixture", "type": typ, "pandora": map[string]any{"version": 1, "settings": settings}})
		if err != nil {
			t.Fatal(err)
		}
		imported, err := clientinput.Decode(formats[0], bytes.NewReader(wire))
		if err != nil {
			t.Fatal(err)
		}
		decoder := json.NewDecoder(bytes.NewReader(imported.Settings))
		decoder.UseNumber()
		settings = nil
		if err := decoder.Decode(&settings); err != nil {
			t.Fatal(err)
		}
		if imported.Type != typ {
			t.Fatal("导入改变了协议类型")
		}
	}
	// 使用测试保留的端口，不增加生产读取监听地址的接口。
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	n := clientcore.Node{Name: "public-core-fixture", Type: typ, Listen: address, Username: "public-local-user", Password: "public-local-pass", Settings: settings}
	runtime, err := clientcore.Start(ctx, clientcore.Config{Version: 1, Nodes: []clientcore.Node{n}}, clientcore.Options{Dialer: dialer})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	return &protocolCoreClient{runtime: runtime, node: n}
}

func (c *protocolCoreClient) DialTCP(ctx context.Context, dest M.Socksaddr) (net.Conn, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", c.node.Listen)
	if err != nil {
		return nil, err
	}
	// SOCKS握手受本次请求取消/期限控制，成功后清理截止，不缩短业务流寿命。
	deadline := time.Now().Add(10 * time.Second)
	if requestDeadline, ok := ctx.Deadline(); ok && requestDeadline.Before(deadline) {
		deadline = requestDeadline
	}
	_ = conn.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	_, err = socks.ClientHandshake5(conn, 1, dest, c.node.Username, c.node.Password)
	stopped := stop()
	if err != nil || !stopped || ctx.Err() != nil {
		_ = conn.Close()
		if err == nil {
			err = ctx.Err()
		}
		if err == nil {
			err = net.ErrClosed
		}
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

func (c *protocolCoreClient) ListenUDP(ctx context.Context, _ M.Socksaddr) (net.PacketConn, error) {
	ctrl, err := (&net.Dialer{}).DialContext(ctx, "tcp", c.node.Listen)
	if err != nil {
		return nil, err
	}
	_ = ctrl.SetDeadline(time.Now().Add(10 * time.Second))
	response, err := socks.ClientHandshake5(ctrl, 3, M.ParseSocksaddr("0.0.0.0:0"), c.node.Username, c.node.Password)
	if err != nil {
		_ = ctrl.Close()
		return nil, err
	}
	_ = ctrl.SetDeadline(time.Time{})
	udp, err := (&net.Dialer{}).DialContext(ctx, "udp", response.Bind.String())
	if err != nil {
		_ = ctrl.Close()
		return nil, err
	}
	packet := &protocolCorePacket{
		PacketConn: streamframe.BoundedPacket(socks.NewAssociatePacketConn(udp, M.Socksaddr{}, ctrl)),
		ctrl:       ctrl, done: make(chan struct{}),
	}
	go func() {
		defer close(packet.done)
		_, _ = io.Copy(io.Discard, ctrl)
		packet.stop()
	}()
	return packet, nil
}
func (c *protocolCoreClient) Close() error { return c.runtime.Close() }

// SOCKS控制TCP是关联生命周期的权威；不能只等无连接UDP的读超时。
type protocolCorePacket struct {
	net.PacketConn
	ctrl net.Conn
	done chan struct{}
	once sync.Once
}

func (p *protocolCorePacket) stop() {
	p.once.Do(func() { _ = p.ctrl.Close(); _ = p.PacketConn.Close() })
}
func (p *protocolCorePacket) Close() error {
	p.stop()
	<-p.done
	return nil
}
