package outbound

import (
	"context"
	"errors"
	"testing"

	"github.com/aegispanel/nodeagent/core"
	M "github.com/sagernet/sing/common/metadata"
)

// 只连公网的拨号器：TCP 与 UDP 都按解析后的地址预检，回环、私网地址拒绝；不认 direct 以外的底层拨号器。
func TestPublicDialerRefusesNonPublic(t *testing.T) {
	d, err := PublicDialer(NewDirect("direct", "", nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, network := range []string{"tcp", "udp"} {
		for _, host := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "::1", "localhost"} {
			if _, err := d.DialContext(context.Background(), network, M.ParseSocksaddrHostPort(host, 443)); !errors.Is(err, core.ErrNonPublicTarget) {
				t.Fatalf("%s %s 应被拒，实际 %v", network, host, err)
			}
		}
	}
	if _, err := d.ListenPacket(context.Background(), M.ParseSocksaddrHostPort("192.0.2.1", 53)); err == nil {
		t.Fatal("只连公网的拨号器不该直接开 UDP socket")
	}
	if _, err := PublicDialer(nil); err == nil {
		t.Fatal("底层不是 direct 时应报错")
	}
}

func TestPublicOnlyParse(t *testing.T) {
	for raw, want := range map[any]bool{true: true, false: false} {
		if got, err := PublicOnly(map[string]any{PublicOnlyKey: raw}); err != nil || got != want {
			t.Fatalf("%v → %v %v", raw, got, err)
		}
	}
	if got, err := PublicOnly(map[string]any{}); err != nil || got {
		t.Fatal("没给应为 false")
	}
	if _, err := PublicOnly(map[string]any{PublicOnlyKey: "true"}); err == nil {
		t.Fatal("文本应报错")
	}
}
