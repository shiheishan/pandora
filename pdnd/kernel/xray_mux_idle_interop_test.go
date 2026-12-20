//go:build interop

package kernel

// Xray 的 mux（mux.cool）客户端：上一代排空时关掉没有子流的复用连接，下一个请求开新连接（outer_idle.go）。
// 用完整的 Xray 实例（socks 入站 → vless / vmess 出站、开 mux），与其它外部客户端门一样不进 race 套件。

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"
	xraycore "github.com/xtls/xray-core/core"
	_ "github.com/xtls/xray-core/main/distro/all"

	"github.com/aegispanel/nodeagent/core"
)

func TestExternalXrayMuxIdleOuterInterop(t *testing.T) {
	for _, tc := range []struct {
		proto string
		raw   map[string]any
		user  map[string]any
	}{
		{"vless", map[string]any{"network": "tcp"}, map[string]any{"encryption": "none"}},
		{"vmess", map[string]any{"security": "aes-128-gcm"}, map[string]any{"security": "aes-128-gcm"}},
	} {
		t.Run(tc.proto, func(t *testing.T) {
			echo := startLifecycleEcho(t, false)
			id := uuid.NewString()
			c, port, _ := startLifecycleCore(t, lifecycleProto{name: tc.proto, raw: tc.raw}, []core.User{{ID: 7403, UUID: id}})
			tc.user["id"] = id
			socksPort := reservePort(t)
			config, err := json.Marshal(map[string]any{
				"log":      map[string]any{"loglevel": "none"},
				"inbounds": []any{map[string]any{"listen": "127.0.0.1", "port": socksPort, "protocol": "socks", "settings": map[string]any{"auth": "noauth"}}},
				"outbounds": []any{map[string]any{
					"protocol": tc.proto,
					"settings": map[string]any{"vnext": []any{map[string]any{"address": "127.0.0.1", "port": port, "users": []any{tc.user}}}},
					"mux":      map[string]any{"enabled": true, "concurrency": 8},
				}},
			})
			if err != nil {
				t.Fatal(err)
			}
			xray, err := xraycore.StartInstance("json", config)
			if err != nil {
				t.Fatal(err)
			}
			defer xray.Close()
			dial := func() (net.Conn, error) { return xraySOCKSConnect(socksPort, echo.addr()) }
			ok, why := waitFor(5*time.Second, func() (bool, string) {
				conn, err := dial()
				if err != nil {
					return false, err.Error()
				}
				defer conn.Close()
				if err := echoOnce(conn, "ready"); err != nil {
					return false, err.Error()
				}
				return true, ""
			})
			if !ok {
				t.Fatalf("Xray 客户端没就绪：%s", why)
			}
			// 就绪探测那条子流结束后，Xray 留着这条复用连接；等它空过一个时限再进公共步骤。
			time.Sleep(time.Second)
			if n := c.CloseIdleOuter(600 * time.Millisecond); n != 1 {
				t.Fatalf("就绪探测后空着的复用连接关了 %d 条，期望 1", n)
			}
			time.Sleep(300 * time.Millisecond)
			checkIdleOuterClosed(t, c, dial)
		})
	}
}

// xraySOCKSConnect 经 Xray 的 socks 入站（无认证）CONNECT 到 target。
func xraySOCKSConnect(socksPort int, target *net.TCPAddr) (net.Conn, error) {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", itoa(socksPort)), time.Second)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (net.Conn, error) { _ = conn.Close(); return nil, err }
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	request := append([]byte{5, 1, 0, 5, 1, 0, 1}, target.IP.To4()...)
	request = append(request, byte(target.Port>>8), byte(target.Port))
	if _, err := conn.Write(request); err != nil {
		return fail(err)
	}
	reply := make([]byte, 12)
	if _, err := io.ReadFull(conn, reply); err != nil {
		return fail(err)
	}
	if reply[1] != 0 || reply[3] != 0 {
		return fail(fmt.Errorf("socks reply=%v", reply))
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}
