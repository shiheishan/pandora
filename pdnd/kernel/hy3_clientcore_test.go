package kernel

import (
	"context"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/clientcore"
	"github.com/aegispanel/nodeagent/outbound"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/protocol/socks"
)

// 用统一入口而非直接调参考客户端，确保本地 SOCKS5 真的经 TCP fallback 承载。
func TestHY3ClientCoreFallback(t *testing.T) {
	port := freeTCPUDPPort(t)
	startHY3NodeOn(t, port, map[string]any{"hy3_caps": "tcp-fallback,fec"})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	local := ln.Addr().String()
	_ = ln.Close()
	n := clientcore.Node{Name: "fallback fixture", Type: "hy3", Listen: local, Username: "public-local-user", Password: "public-local-password", Settings: map[string]any{
		"server": "127.0.0.1", "server_port": port, "password": hy3TestUser, "insecure": true, "tcp_fallback": true, "caps": "tcp-fallback,fec", "fec_group": 2,
	}}
	r, err := clientcore.Start(context.Background(), clientcore.Config{Version: 1, Nodes: []clientcore.Node{n}}, clientcore.Options{Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	c, err := net.DialTimeout("tcp", local, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := socks.ClientHandshake5(c, 1, M.ParseSocksaddr("echo.test:80"), n.Username, n.Password); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(c, "fallback TCP"); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len("fallback TCP"))
	if _, err := io.ReadFull(c, buf); err != nil || string(buf) != "fallback TCP" {
		t.Fatal(err)
	}
	proxy, err := outbound.New(outbound.Options{Tag: "socks", Type: "socks5", Settings: map[string]any{"server": "127.0.0.1", "server_port": mustPort(t, local), "username": n.Username, "password": n.Password}, Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	pc, err := proxy.ListenUDP(context.Background(), M.ParseSocksaddr("127.0.0.1:53"))
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	_ = pc.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := pc.WriteTo([]byte("fallback UDP"), M.ParseSocksaddr("127.0.0.1:53")); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 4096)
	size, _, err := pc.ReadFrom(data)
	if err != nil || string(data[:size]) != "fallback UDP" {
		t.Fatalf("UDP=%q err=%v", data[:size], err)
	}
}
func mustPort(t *testing.T, s string) int {
	t.Helper()
	_, p, err := net.SplitHostPort(s)
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
