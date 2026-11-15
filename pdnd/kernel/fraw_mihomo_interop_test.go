//go:build interop_mihomo

package kernel

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"net"
	"os"
	"testing"

	"github.com/aegispanel/nodeagent/core"
	"github.com/pion/transport/v5/stdnet"
)

// 独立Mihomo和pandora-core进程经动态Fraw访问真实目标，不接管系统流量。
func TestExternalMihomoFrawClientCore(t *testing.T) {
	mihomo, binary := os.Getenv("MIHOMO_BIN"), os.Getenv("PANDORA_CORE_BIN")
	if mihomo == "" || binary == "" {
		t.Skip("需要MIHOMO_BIN/PANDORA_CORE_BIN及对应SHA256；跳过不是互通通过")
	}
	requireExternalBinarySHA256(t, mihomo, "MIHOMO_SHA256")
	requireExternalBinarySHA256(t, binary, "PANDORA_CORE_SHA256")
	for _, mode := range []string{"https", "websocket", "mihomo-input", "singbox-input"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			network, err := stdnet.NewNet()
			if err != nil {
				t.Fatal(err)
			}
			tlsConfig := testXHTTPServerTLSConfig(t)
			listener, err := tls.Listen("tcp", "127.0.0.1:0", tlsConfig)
			if err != nil {
				t.Fatal(err)
			}
			spec := InboundSpec{Config: core.InboundConfig{Tag: "interop", Protocol: "fraw", Port: 443}}
			value, err := newFrawAdapter(spec)
			if err != nil {
				_ = listener.Close()
				t.Fatal(err)
			}
			adapter := value.(*frawAdapter)
			defer adapter.Close()
			if err := adapter.AddUsers([]core.User{{ID: 7, UUID: "interop-user-fixture"}}); err != nil {
				_ = listener.Close()
				t.Fatal(err)
			}
			allow := func(ip net.IP) bool { return ip.IsLoopback() }
			if err := adapter.startOn(ctx, spec, AdapterHooks{DataPlane: interopDialPlane{}}, listener, network, allow, allow); err != nil {
				t.Fatal(err)
			}
			pin := sha256.Sum256(tlsConfig.Certificates[0].Certificate[0])
			signaling := "https"
			if mode == "websocket" || mode == "singbox-input" {
				signaling = "websocket"
			}
			settings := map[string]any{
				"endpoint": "https://" + listener.Addr().String(), "user": "7", "password": "interop-user-fixture",
				"certificate_sha256": hex.EncodeToString(pin[:]), "candidate_ips": []string{"127.0.0.1"},
				"mode": "datachannel", "wire_version": 1, "signaling": signaling,
			}
			runClientCoreMihomo(t, mihomo, binary, mode, "fraw", settings)
		})
	}
}
