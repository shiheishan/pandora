package clientcore

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/clientinput"
	"github.com/aegispanel/nodeagent/outbound"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/protocol/socks"
	"github.com/sagernet/sing/protocol/socks/socks5"
)

func TestImportedNodeRealTCPUDP(t *testing.T) {
	for _, format := range []string{"mihomo", "sing-box"} {
		t.Run(format, func(t *testing.T) {
			_, fixture := startNode(t, false)
			ext := map[string]any{"caps": "fec", "fec_group": 2, "certificate_sha256": fixture.Settings["certificate_sha256"]}
			v := map[string]any{"name": "import-fixture", "type": "hy3", "server": fixture.Settings["server"], "port": fixture.Settings["server_port"], "password": fixture.Settings["password"], "sni": "node.test", "pandora": ext}
			if format == "sing-box" {
				v = map[string]any{"tag": "import-fixture", "type": "hy3", "server": fixture.Settings["server"], "server_port": fixture.Settings["server_port"], "password": fixture.Settings["password"], "tls": map[string]any{"enabled": true, "server_name": "node.test"}, "pandora": ext}
			}
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			// JSON 是 YAML 子集；独立导入包另测 YAML 文本形式。
			imported, err := clientinput.Decode(format, strings.NewReader(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			b, err = json.Marshal(imported.Settings)
			if err != nil {
				t.Fatal(err)
			}
			var settings map[string]any
			if err := json.Unmarshal(b, &settings); err != nil {
				t.Fatal(err)
			}
			n := fixture
			n.Name, n.Type, n.Settings = imported.Name, imported.Type, settings
			r, err := Start(context.Background(), Config{Version: 1, Nodes: []Node{n}}, Options{Dialer: outbound.NewDirect("network", "", nil)})
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			c, _ := openSocks(t, r.Addresses()[0], n, socks5.CommandConnect)
			if _, err := io.WriteString(c, "imported TCP"); err != nil {
				t.Fatal(err)
			}
			got := make([]byte, len("imported TCP"))
			if _, err := io.ReadFull(c, got); err != nil || string(got) != "imported TCP" {
				t.Fatal("导入 TCP 失败", err)
			}
			_ = c.Close()
			ctrl, resp := openSocks(t, r.Addresses()[0], n, socks5.CommandUDPAssociate)
			socket, err := net.Dial("udp", resp.Bind.String())
			if err != nil {
				t.Fatal(err)
			}
			packet := socks.NewAssociatePacketConn(socket, M.ParseSocksaddr("example.test:53"), ctrl)
			defer packet.Close()
			_ = socket.SetDeadline(time.Now().Add(3 * time.Second))
			if _, err := packet.WriteTo([]byte("imported UDP"), M.ParseSocksaddr("example.test:53")); err != nil {
				t.Fatal(err)
			}
			got = make([]byte, 4096)
			size, _, err := packet.ReadFrom(got)
			if err != nil || string(got[:size]) != "imported UDP" {
				t.Fatal("导入 UDP 失败", err)
			}
		})
	}
}
