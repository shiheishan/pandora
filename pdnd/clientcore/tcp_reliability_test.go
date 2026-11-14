package clientcore

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/outbound"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/protocol/socks"
)

type confirmingHandler struct{}

func (confirmingHandler) NewConnectionEx(_ context.Context, c net.Conn, _, dest M.Socksaddr, _ N.CloseHandlerFunc) {
	defer c.Close()
	if dest.Fqdn == "refused.test" {
		_ = c.(N.HandshakeFailure).HandshakeFailure(errors.New("target refused"))
		return
	}
	if err := c.(N.HandshakeSuccess).HandshakeSuccess(); err != nil {
		return
	}
	data, err := io.ReadAll(c)
	if err != nil && !errors.Is(err, io.EOF) {
		return
	}
	_, _ = c.Write(append([]byte("reply:"), data...))
}
func (confirmingHandler) NewPacketConnectionEx(_ context.Context, c N.PacketConn, _, _ M.Socksaddr, _ N.CloseHandlerFunc) {
	_ = c.Close()
}

func TestSOCKSTargetConfirmationAndHalfClose(t *testing.T) {
	_, n := startNodeHandler(t, context.Background(), false, confirmingHandler{})
	r, err := Start(context.Background(), Config{Version: 1, Nodes: []Node{n}}, Options{Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	refused, err := net.Dial("tcp", r.Addresses()[0])
	if err != nil {
		t.Fatal(err)
	}
	defer refused.Close()
	_ = refused.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := socks.ClientHandshake5(refused, 1, M.ParseSocksaddr("refused.test:80"), n.Username, n.Password); err == nil {
		t.Fatal("远端拒绝却回 SOCKS success")
	}
	c, _ := openSocks(t, r.Addresses()[0], n, 1)
	defer c.Close()
	if _, err := io.WriteString(c, "upload"); err != nil {
		t.Fatal(err)
	}
	if err := c.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(c)
	if err != nil || string(got) != "reply:upload" {
		t.Fatalf("半关闭丢失下行: %q %v", got, err)
	}
}
