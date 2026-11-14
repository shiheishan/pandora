package clientcore

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aegispanel/nodeagent/outbound"
	M "github.com/sagernet/sing/common/metadata"
)

type noNetwork struct{ calls atomic.Int32 }

func (d *noNetwork) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	d.calls.Add(1)
	return nil, errors.New("预检不允许网络")
}
func (d *noNetwork) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	d.calls.Add(1)
	return nil, errors.New("预检不允许网络")
}

func TestPreflightUsesStartupValidationWithoutNetwork(t *testing.T) {
	base := Node{Name: "test", Type: "hy3", Listen: "127.0.0.1:0", Username: "local-user-fixture", Password: "local-pass-fixture"}
	for _, bad := range []bool{false, true} {
		n := base
		n.Settings = map[string]any{"server": "node.example.test", "server_port": 443, "password": "fixture"}
		if bad {
			n.Settings["caps"] = "mp"
		}
		cfg := Config{Version: 1, Nodes: []Node{n}}
		data, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		_, decodeErr := Decode(strings.NewReader(string(data)))
		dialer := &noNetwork{}
		r, startErr := Start(context.Background(), cfg, Options{Dialer: dialer})
		if r != nil {
			_ = r.Close()
		}
		if (decodeErr != nil) != bad || (startErr != nil) != bad {
			t.Fatalf("decode/start 校验不一致: bad=%v decode=%v start=%v", bad, decodeErr, startErr)
		}
		if dialer.calls.Load() != 0 {
			t.Fatal("校验或准备出站时触发了网络")
		}
	}
}

func TestPreflightValidatesAllBeforeBinding(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	n := Node{Name: "first", Type: "hy3", Listen: ln.Addr().String(), Username: "local-user-fixture", Password: "local-pass-fixture",
		Settings: map[string]any{"server": "node.example.test", "server_port": 443, "password": "fixture"}}
	bad := n
	bad.Name = "second"
	bad.Settings = map[string]any{"server": "node.example.test", "server_port": 443, "password": "fixture", "caps": "mp"}
	_, err = Start(context.Background(), Config{Version: 1, Nodes: []Node{n, bad}}, Options{Dialer: outbound.NewDirect("network", "", nil)})
	if err == nil || errors.Is(err, ErrListen) {
		t.Fatal("应先报告配置错误，而不是绑定首个已占用端口", err)
	}
}
