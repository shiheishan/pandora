package clientcore

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/stdnet"
)

type protocolNoNetwork struct{ noNetwork }

func (*protocolNoNetwork) FrawNetwork() (transport.Net, error) { return stdnet.NewNet() }

func protocolSettings(typ string) map[string]any {
	if typ == "fless" {
		key := make([]byte, 32)
		key[0] = 9
		return map[string]any{"server": "node.example.test", "server_port": 443, "password": "public-protocol-fixture", "server_name": "node.example.test", "public_key": base64.RawURLEncoding.EncodeToString(key), "short_id": "01020304", "wire_version": 1, "carrier": "direct"}
	}
	return map[string]any{"endpoint": "https://signal.example.test", "user": "public-user-fixture", "password": "public-protocol-fixture", "candidate_ips": []string{"192.0.2.1"}, "mode": "datachannel", "wire_version": 1}
}

func TestProtocolPreflightAndStartupWithoutNetwork(t *testing.T) {
	for _, typ := range []string{"fless", "fraw"} {
		t.Run(typ, func(t *testing.T) {
			n := Node{Name: "public-protocol-fixture", Type: typ, Listen: "127.0.0.1:0", Username: "public-local-user", Password: "public-local-pass", Settings: protocolSettings(typ)}
			cfg := Config{Version: 1, Nodes: []Node{n}}
			wire, _ := json.Marshal(cfg)
			if _, err := Decode(strings.NewReader(string(wire))); err != nil {
				t.Fatal("合法协议预检失败：", err)
			}
			dialer := &protocolNoNetwork{}
			r, err := Start(t.Context(), cfg, Options{Dialer: dialer})
			if err != nil {
				t.Fatal("合法协议启动失败：", err)
			}
			_ = r.Close()
			if dialer.calls.Load() != 0 {
				t.Fatal("预检或构造出站触发网络")
			}
			n.Settings["wire_version"] = 2
			cfg.Nodes[0] = n
			wire, _ = json.Marshal(cfg)
			if _, err := Decode(strings.NewReader(string(wire))); err == nil {
				t.Fatal("预检接受未知wire版本")
			}
			if r, err := Start(context.Background(), cfg, Options{Dialer: dialer}); err == nil {
				_ = r.Close()
				t.Fatal("启动接受未知wire版本")
			}
		})
	}
}

func TestProtocolPreflightRejectsUnsupportedModesBeforeBinding(t *testing.T) {
	for _, typ := range []string{"fless", "fraw"} {
		t.Run(typ, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			first := Node{Name: "first", Type: typ, Listen: listener.Addr().String(), Username: "public-local-user", Password: "public-local-pass", Settings: protocolSettings(typ)}
			bad := first
			bad.Name, bad.Settings = "second", protocolSettings(typ)
			bad.Settings["mode"] = "srtp"
			_, err = Start(t.Context(), Config{Version: 1, Nodes: []Node{first, bad}}, Options{Dialer: &protocolNoNetwork{}})
			if err == nil || err == ErrListen {
				t.Fatal("应在绑定第一个端口前拒绝未实现配置：", err)
			}
		})
	}
}

func TestProtocolCapabilitiesMatchImplementedModes(t *testing.T) {
	if got := SupportedTypes(); !reflect.DeepEqual(got, []string{"fless", "fraw", "hy3"}) {
		t.Fatalf("入口类型=%v", got)
	}
	features := SupportedFeatures()
	for _, typ := range []string{"fless", "fraw"} {
		if len(features[typ]) == 0 {
			t.Fatal("缺少实际协议特性：", typ)
		}
		for _, feature := range features[typ] {
			if feature == "preshared" || feature == "stable" || (typ == "fless" && feature == "media") {
				t.Fatal("未完成模式被当作已支持：", typ, feature)
			}
		}
	}
	if !slices.Contains(features["fraw"], "media") {
		t.Fatal("fraw 媒体模式已实现却没声明")
	}
}
