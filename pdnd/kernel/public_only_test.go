package kernel

import (
	"context"
	"errors"
	"testing"

	"github.com/aegispanel/nodeagent/core"
	"github.com/aegispanel/nodeagent/outbound"
	"github.com/aegispanel/nodeagent/route"
	M "github.com/sagernet/sing/common/metadata"
)

// 链式组外部落地带 public_only：出站连上游只连公网，上游在回环上（127.0.0.1）就拒；同一种上游不带这个键照常连。
func TestRuntimePublicOnlyRefusesLoopbackUpstream(t *testing.T) {
	ext, own := newGroupTestProxy(t, "ext"), newGroupTestProxy(t, "own")
	ob := ext.outbound()
	ob.Settings[outbound.PublicOnlyKey] = true
	r, err := Build(&core.Routing{
		Final:     "ext",
		Outbounds: []core.Outbound{ob, own.outbound()},
		Routes:    []core.Route{{Matcher: map[string]any{"domain": []any{"own.test"}}, OutboundTag: "own"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := r.DialTCP(context.Background(), route.Meta{UserID: 1, Network: "tcp", Domain: "site.test"}, M.ParseSocksaddrHostPort("site.test", 80)); !errors.Is(err, core.ErrNonPublicTarget) {
		t.Fatalf("public_only 的出站连回环上游应被拒，实际 %v", err)
	}
	conn, err := r.DialTCP(context.Background(), route.Meta{UserID: 1, Network: "tcp", Domain: "own.test"}, M.ParseSocksaddrHostPort("own.test", 80))
	if err != nil {
		t.Fatalf("对照：不带 public_only 的出站应照常连回环上游：%v", err)
	}
	_ = conn.Close()
}

// public_only 由 kernel 读走：交给出站的 settings 里没有这个键，原配置不改；值不是布尔时整份路由构建失败。
func TestUpstreamDialerStripsPublicOnly(t *testing.T) {
	shared := outbound.NewDirect("direct", "", nil)
	orig := map[string]any{"server": "192.0.2.1", "server_port": 8080, outbound.PublicOnlyKey: true, outbound.SendThroughKey: "192.0.2.10"}
	dialer, settings, err := upstreamDialer(core.Outbound{Tag: "p", Type: "http", Settings: orig}, shared)
	if err != nil {
		t.Fatal(err)
	}
	if len(settings) != 2 {
		t.Fatalf("交给出站的 settings 应去掉 public_only 与 send_through：%v", settings)
	}
	if _, ok := orig[outbound.PublicOnlyKey]; !ok {
		t.Fatal("不能改调用方的配置")
	}
	if dialer == outbound.Dialer(shared) {
		t.Fatal("带 public_only 应换成只连公网的拨号器")
	}
	_, settings, err = upstreamDialer(core.Outbound{Tag: "p", Type: "http", Settings: map[string]any{outbound.PublicOnlyKey: false}}, shared)
	if _, ok := settings[outbound.PublicOnlyKey]; err != nil || ok {
		t.Fatalf("public_only false 应去掉键且不报错：%v %v", settings, err)
	}
	if _, err := Build(&core.Routing{Outbounds: []core.Outbound{{Tag: "p", Type: "http",
		Settings: map[string]any{"server": "192.0.2.1", "server_port": 8080, outbound.PublicOnlyKey: "yes"}}}}); err == nil {
		t.Fatal("public_only 不是布尔时整份路由应构建失败")
	}
}
