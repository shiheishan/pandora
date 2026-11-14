package kernel

import (
	"context"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/clientcore"
	"github.com/aegispanel/nodeagent/core"
	"github.com/aegispanel/nodeagent/outbound"
	"github.com/aegispanel/nodeagent/route"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/protocol/socks"
)

type halfClosePlane struct{ listener net.Listener }

func (p halfClosePlane) DialTCP(ctx context.Context, _ route.Meta, _ M.Socksaddr) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "tcp", p.listener.Addr().String())
}
func (p halfClosePlane) ListenUDP(context.Context, route.Meta, M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

func TestHY3ClientCoreHalfClose(t *testing.T) {
	echo, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		c, err := echo.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		b, err := io.ReadAll(c)
		if err != nil {
			return
		}
		_, _ = c.Write(append([]byte("after FIN:"), b...))
		_ = c.(*net.TCPConn).CloseWrite()
	}()
	cert, key := testXHTTPServerCertFiles(t)
	port := freeUDPPort(t)
	spec := InboundSpec{Config: core.InboundConfig{Protocol: "hysteria2", Listen: "127.0.0.1", Port: port, Raw: map[string]any{"cert_path": cert, "key_path": key, "network": "udp"}}}
	a, err := newHysteria2Adapter(spec)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := a.Start(ctx, spec, AdapterHooks{DataPlane: halfClosePlane{echo}}); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.AddUsers([]core.User{{ID: 7, UUID: hy3TestUser}}); err != nil {
		t.Fatal(err)
	}
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	local := probe.Addr().String()
	_ = probe.Close()
	n := clientcore.Node{Name: "halfclose", Type: "hy3", Listen: local, Username: "public-local-user", Password: "public-local-password", Settings: map[string]any{"server": "127.0.0.1", "server_port": port, "password": hy3TestUser, "insecure": true}}
	r, err := clientcore.Start(ctx, clientcore.Config{Version: 1, Nodes: []clientcore.Node{n}}, clientcore.Options{Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	c, err := net.Dial("tcp", local)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := socks.ClientHandshake5(c, 1, M.ParseSocksaddr("example.test:80"), n.Username, n.Password); err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(c, "request "+strconv.Itoa(port))
	_ = c.(*net.TCPConn).CloseWrite()
	got, err := io.ReadAll(c)
	if err != nil || string(got) != "after FIN:request "+strconv.Itoa(port) {
		t.Fatalf("lost response %q: %v", got, err)
	}
	<-serverDone
}
