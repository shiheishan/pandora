package clientcore

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/outbound"
	M "github.com/sagernet/sing/common/metadata"
)

func TestUDPAssociationPinsFirstValidSource(t *testing.T) {
	_, n := startNode(t, false)
	r, err := Start(context.Background(), Config{Version: 1, Nodes: []Node{n}}, Options{Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ctrl, resp := openSocks(t, r.Addresses()[0], n, 3)
	defer ctrl.Close()
	first, err := net.Dial("udp", resp.Bind.String())
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := net.Dial("udp", resp.Bind.String())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	var frame bytes.Buffer
	frame.Write([]byte{0, 0, 0})
	if err := M.SocksaddrSerializer.WriteAddrPort(&frame, M.ParseSocksaddr("example.test:53")); err != nil {
		t.Fatal(err)
	}
	frame.WriteString("owner")
	_ = first.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := first.Write(frame.Bytes()); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4096)
	if _, err := first.Read(buf); err != nil {
		t.Fatal(err)
	}
	_ = second.SetDeadline(time.Now().Add(150 * time.Millisecond))
	_, _ = second.Write(frame.Bytes())
	if _, err := second.Read(buf); err == nil {
		t.Fatal("另一 UDP 源抢占了关联")
	}
	// 被拒的来源不能把后续正常回包重定向到自己。
	_, _ = first.Write(frame.Bytes())
	if _, err := first.Read(buf); err != nil {
		t.Fatal("合法来源被影响", err)
	}
}
