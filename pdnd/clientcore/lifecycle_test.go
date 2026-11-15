package clientcore

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/outbound"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/protocol/socks"
)

func TestHY3RemoteCloseNotification(t *testing.T) {
	serverCtx, stopServer := context.WithCancel(context.Background())
	defer stopServer()
	_, n := startNodeContext(t, serverCtx, false)
	// 直接构造出站以验证远端关闭能唤醒尚在等包的读者。
	out, err := outbound.New(outbound.Options{Type: "hy3", Settings: n.Settings, Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	pc, err := out.ListenUDP(context.Background(), M.Socksaddr{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	result := make(chan error, 1)
	go func() { _, _, err := pc.ReadFrom(make([]byte, 4096)); result <- err }()
	stopServer()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("远端断线返回成功")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("远端断线未唤醒 UDP")
	}
	// 后续请求不能继续使用已失效会话；取消后可立即返回。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := out.DialTCP(ctx, M.ParseSocksaddr("example.test:80")); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestHY3UDPReadDeadlineUpdates(t *testing.T) {
	_, n := startNode(t, false)
	out, err := outbound.New(outbound.Options{Type: "hy3", Settings: n.Settings, Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	pc, err := out.ListenUDP(context.Background(), M.Socksaddr{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	result := make(chan error, 1)
	go func() { _, _, err := pc.ReadFrom(make([]byte, 4096)); result <- err }()
	_ = pc.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
	select {
	case err := <-result:
		if e, ok := err.(net.Error); !ok || !e.Timeout() {
			t.Fatal("截止没有返回超时", err)
		}
	case <-time.After(time.Second):
		t.Fatal("已等待读者没有收到新截止")
	}
	_ = pc.SetReadDeadline(time.Time{})
	if _, err := pc.WriteTo([]byte("after deadline"), M.ParseSocksaddr("example.test:53")); err != nil {
		t.Fatal(err)
	}
	_ = pc.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 4096)
	size, _, err := pc.ReadFrom(buf)
	if err != nil || string(buf[:size]) != "after deadline" {
		t.Fatal("清除截止后无法恢复", err)
	}
}

// ListenUDP 的 ctx 只管建立（同 net.ListenConfig）：宿主（如 mihomo）拿拨号超时的 ctx 来建，
// 建好就取消；通道要活到 Close，不能跟着 ctx 一起断。
func TestHY3UDPOutlivesSetupContext(t *testing.T) {
	_, n := startNode(t, false)
	out, err := outbound.New(outbound.Options{Type: "hy3", Settings: n.Settings, Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	ctx, cancel := context.WithCancel(context.Background())
	pc, err := out.ListenUDP(ctx, M.Socksaddr{})
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if _, err := pc.WriteTo([]byte("after setup"), M.ParseSocksaddr("example.test:53")); err != nil {
		t.Fatal(err)
	}
	_ = pc.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 4096)
	size, _, err := pc.ReadFrom(buf)
	if err != nil || string(buf[:size]) != "after setup" {
		t.Fatal("建立用的 ctx 取消后 UDP 通道不可用", err)
	}
}

func TestRuntimeMultipleNodesIsolation(t *testing.T) {
	_, good := startNode(t, false)
	bad := good
	bad.Name = "invalid remote"
	bad.Settings = map[string]any{}
	for k, v := range good.Settings {
		bad.Settings[k] = v
	}
	bad.Settings["password"] = "wrong remote credential"
	r, err := Start(context.Background(), Config{Version: 1, Nodes: []Node{good, bad}}, Options{Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	c, _ := openSocks(t, r.Addresses()[0], good, 1)
	defer c.Close()
	_, _ = io.WriteString(c, "healthy")
	got := make([]byte, 7)
	if _, err := io.ReadFull(c, got); err != nil || string(got) != "healthy" {
		t.Fatal(err)
	}
	// 第二节点认证失败不关闭第一节点；第三个请求继续复用健康的连接。
	raw, err := net.Dial("tcp", r.Addresses()[1])
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := socks.ClientHandshake5(raw, 1, M.ParseSocksaddr("example.test:80"), bad.Username, bad.Password); err == nil {
		t.Fatal("错误远端凭据被接受")
	}
	_, _ = io.WriteString(c, "healthy")
	if _, err := io.ReadFull(c, got); err != nil || strings.TrimSpace(string(got)) != "healthy" {
		t.Fatal(err)
	}
}
