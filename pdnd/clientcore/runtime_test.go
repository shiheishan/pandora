package clientcore

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"io"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/hy3wire"
	hy2 "github.com/aegispanel/nodeagent/internal/nativewire/hysteria2"
	"github.com/aegispanel/nodeagent/outbound"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	aTLS "github.com/sagernet/sing/common/tls"
	"github.com/sagernet/sing/protocol/socks"
	"github.com/sagernet/sing/protocol/socks/socks5"
)

// Addresses 仅供测试读取随机分配的本地端口。
func (r *Runtime) Addresses() []string {
	result := make([]string, 0, len(r.nodes))
	for _, n := range r.nodes {
		result = append(result, n.listener.Addr().String())
	}
	return result
}

// 真实 HTTP/3 服务端，只替换其目标数据面为回声，不导入 kernel/面板。
type testTLS struct{ config *tls.Config }

func (t *testTLS) ServerName() string                 { return t.config.ServerName }
func (t *testTLS) SetServerName(s string)             { t.config.ServerName = s }
func (t *testTLS) NextProtos() []string               { return t.config.NextProtos }
func (t *testTLS) SetNextProtos(s []string)           { t.config.NextProtos = s }
func (t *testTLS) STDConfig() (*tls.Config, error)    { return t.config, nil }
func (t *testTLS) Client(net.Conn) (aTLS.Conn, error) { return nil, net.ErrClosed }
func (t *testTLS) Server(net.Conn) (aTLS.Conn, error) { return nil, net.ErrClosed }
func (t *testTLS) Start() error                       { return nil }
func (t *testTLS) Close() error                       { return nil }
func (t *testTLS) Clone() aTLS.Config                 { return &testTLS{t.config.Clone()} }

type echoHandler struct{}

func (echoHandler) NewConnectionEx(_ context.Context, c net.Conn, _, _ M.Socksaddr, _ N.CloseHandlerFunc) {
	defer c.Close()
	if err := c.(N.HandshakeSuccess).HandshakeSuccess(); err != nil {
		return
	}
	_, _ = io.Copy(c, c)
}
func (echoHandler) NewPacketConnectionEx(_ context.Context, c N.PacketConn, _, _ M.Socksaddr, _ N.CloseHandlerFunc) {
	defer c.Close()
	// sing 的包接口由客户端上传的目标保持原样返回。
	for {
		b := buf.NewSize(4096)
		dest, err := c.ReadPacket(b)
		if err != nil {
			b.Release()
			return
		}
		if err = c.WritePacket(b, dest); err != nil {
			return
		}
	}
}

type recordingDialer struct {
	outbound.Dialer
	udp atomic.Int32
}

func (d *recordingDialer) DialContext(ctx context.Context, n string, a M.Socksaddr) (net.Conn, error) {
	if n == "udp" {
		d.udp.Add(1)
	}
	return d.Dialer.DialContext(ctx, n, a)
}

func startNode(t *testing.T, obfs bool) (*hy2.Service[string], Node) {
	return startNodeContext(t, context.Background(), obfs)
}

func startNodeContext(t *testing.T, parent context.Context, obfs bool) (*hy2.Service[string], Node) {
	return startNodeHandler(t, parent, obfs, echoHandler{})
}

func startNodeHandler(t *testing.T, parent context.Context, obfs bool, handler hy2.ServerHandler) (*hy2.Service[string], Node) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"node.test"}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(der)
	cfg := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS13}
	opts := hy2.ServiceOptions{Context: parent, Logger: logger.NOP(), TLSConfig: &testTLS{cfg}, Handler: handler, UDPTimeout: time.Minute, ServerCaps: hy3wire.CapFEC}
	if obfs {
		opts.Obfs2Password = "public-obfs-fixture"
	}
	svc, err := hy2.NewService[string](opts)
	if err != nil {
		t.Fatal(err)
	}
	svc.UpdateUsers([]string{"fixture"}, []string{"public-test-credential"})
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(pc); err != nil {
		_ = pc.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close(); _ = pc.Close() })
	_, p, _ := net.SplitHostPort(pc.LocalAddr().String())
	port, _ := strconv.Atoi(p)
	settings := map[string]any{"server": "127.0.0.1", "server_port": port, "password": "public-test-credential", "server_name": "node.test", "certificate_sha256": hex.EncodeToString(hash[:]), "caps": "fec", "fec_group": 2}
	if obfs {
		settings["obfs"] = "obfs2"
		settings["obfs_password"] = "public-obfs-fixture"
	}
	return svc, Node{Name: "fixture", Type: "hy3", Listen: "127.0.0.1:0", Username: "public-local-user", Password: "public-local-password", Settings: settings}
}

func openSocks(t *testing.T, addr string, n Node, cmd byte) (net.Conn, socks5.Response) {
	t.Helper()
	c, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	resp, err := socks.ClientHandshake5(c, cmd, M.ParseSocksaddr("example.test:53"), n.Username, n.Password)
	if err != nil {
		_ = c.Close()
		t.Fatal(err)
	}
	return c, resp
}

func TestRuntimeHY3TCPUDP(t *testing.T) {
	for _, obfs := range []bool{false, true} {
		t.Run(strconv.FormatBool(obfs), func(t *testing.T) {
			_, n := startNode(t, obfs)
			d := &recordingDialer{Dialer: outbound.NewDirect("test-network", "", nil)}
			r, err := Start(context.Background(), Config{Version: 1, Nodes: []Node{n}}, Options{Dialer: d})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = r.Close() })
			addr := r.Addresses()[0]
			c, _ := openSocks(t, addr, n, socks5.CommandConnect)
			payload := strings.Repeat("echo", 4096)
			go func() { _, _ = io.WriteString(c, payload) }()
			got := make([]byte, len(payload))
			if _, err := io.ReadFull(c, got); err != nil || string(got) != payload {
				t.Fatalf("TCP: %v", err)
			}
			_ = c.Close()
			ctrl, resp := openSocks(t, addr, n, socks5.CommandUDPAssociate)
			socket, err := net.Dial("udp", resp.Bind.String())
			if err != nil {
				t.Fatal(err)
			}
			packet := socks.NewAssociatePacketConn(socket, M.ParseSocksaddr("example.test:53"), ctrl)
			defer packet.Close()
			_ = socket.SetDeadline(time.Now().Add(3 * time.Second))
			if _, err := packet.WriteTo([]byte("UDP echo"), M.ParseSocksaddr("example.test:53")); err != nil {
				t.Fatal(err)
			}
			buf := make([]byte, 4096)
			size, from, err := packet.ReadFrom(buf)
			if err != nil || string(buf[:size]) != "UDP echo" || from == nil {
				t.Fatalf("UDP %q: %v", buf[:size], err)
			}
			if d.udp.Load() != 1 {
				t.Fatalf("TCP/UDP 未复用注入连接: %d", d.udp.Load())
			}
			_ = r.Close()
			_ = c.SetReadDeadline(time.Now().Add(time.Second))
			if _, err := c.Read(buf); err == nil {
				t.Fatal("核心关闭后连接仍可读")
			}
		})
	}
}

func TestRuntimeAuthPinAndCancel(t *testing.T) {
	_, n := startNode(t, false)
	r, err := Start(context.Background(), Config{Version: 1, Nodes: []Node{n}}, Options{Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	c, err := net.Dial("tcp", r.Addresses()[0])
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := socks.ClientHandshake5(c, socks5.CommandConnect, M.ParseSocksaddr("example.test:80"), n.Username, "incorrect"); err == nil {
		t.Fatal("接受了错误本地密码")
	}
	n.Settings["certificate_sha256"] = strings.Repeat("0", 64)
	bad, err := outbound.New(outbound.Options{Type: "hy3", Settings: n.Settings, Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := bad.DialTCP(ctx, M.ParseSocksaddr("example.test:80")); err == nil {
		t.Fatal("错误证书指纹被接受")
	}
}
