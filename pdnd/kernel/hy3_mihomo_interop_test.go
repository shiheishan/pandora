//go:build interop_mihomo

package kernel

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/clientcore"
	"github.com/aegispanel/nodeagent/core"
	"github.com/aegispanel/nodeagent/outbound"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/protocol/socks/socks5"
)

// 两个独立客户端进程，不修改系统代理、TUN 或现用客户端。
func TestExternalMihomoHY3ClientCore(t *testing.T) {
	mihomo := os.Getenv("MIHOMO_BIN")
	binary := os.Getenv("PANDORA_CORE_BIN")
	if mihomo == "" || binary == "" {
		t.Skip("需要 MIHOMO_BIN/PANDORA_CORE_BIN 和对应的 SHA256")
	}
	requireExternalBinarySHA256(t, mihomo, "MIHOMO_SHA256")
	requireExternalBinarySHA256(t, binary, "PANDORA_CORE_SHA256")
	for _, bin := range []string{mihomo, binary} {
		arg := "--version"
		if bin == mihomo {
			arg = "-v"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		b, err := exec.CommandContext(ctx, bin, arg).CombinedOutput()
		cancel()
		if err != nil {
			t.Fatal("读取测试程序版本失败", err)
		}
		t.Log(strings.TrimSpace(string(b)))
	}
	for _, mode := range []string{"turbo", "fec", "obfs2", "tcp-fallback", "mihomo-input", "singbox-input"} {
		t.Run(mode, func(t *testing.T) { runHY3Mihomo(t, mihomo, binary, mode) })
	}
}

func runHY3Mihomo(t *testing.T, mihomo, binary, mode string) {
	t.Helper()
	port := freeTCPUDPPort(t)
	cert, key := testXHTTPServerCertFiles(t)
	raw := map[string]any{"cert_path": cert, "key_path": key, "hy3_caps": "fec,tcp-fallback"}
	settings := map[string]any{"server": "127.0.0.1", "server_port": port, "password": "interop-user-fixture", "insecure": true}
	switch mode {
	case "fec":
		settings["caps"], settings["fec_group"] = "fec", 2
	case "obfs2":
		raw["obfs"] = map[string]any{"type": "obfs2", "password": "interop-obfs-fixture"}
		settings["obfs"], settings["obfs_password"] = "obfs2", "interop-obfs-fixture"
	case "tcp-fallback":
		settings["caps"], settings["tcp_fallback"] = "tcp-fallback", true
	}
	spec := InboundSpec{Config: core.InboundConfig{Tag: "interop", Protocol: "hysteria2", Listen: "127.0.0.1", Port: port, Raw: raw}}
	a, err := newHysteria2Adapter(spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Validate(spec); err != nil {
		t.Fatal(err)
	}
	if err := a.AddUsers([]core.User{{ID: 7, UUID: "interop-user-fixture"}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := a.Start(ctx, spec, AdapterHooks{DataPlane: interopDialPlane{}}); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	runClientCoreMihomo(t, mihomo, binary, mode, "hy3", settings)
}

// 共用独立进程与实际业务断言，不把某个协议的配置装配带给其它协议。
func runClientCoreMihomo(t *testing.T, mihomo, binary, mode, protocol string, settings map[string]any) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer target.Close()
	udp := hy3InteropUDP(t)
	upload := hy3InteropHalfClose(t)
	local := net.JoinHostPort("127.0.0.1", itoa(reserveTCPPort(t)))
	n := clientcore.Node{Name: "hy3-fixture", Type: protocol, Listen: local, Username: "local-user-fixture", Password: "local-password-fixture", Settings: settings}
	if mode == "mihomo-input" || mode == "singbox-input" {
		n = hy3InteropImport(t, binary, mode, n)
	}
	badAuth := n
	badAuth.Name, badAuth.Listen = "wrong-auth", net.JoinHostPort("127.0.0.1", itoa(reserveTCPPort(t)))
	badAuth.Settings = cloneSettings(settings)
	badAuth.Settings["password"] = "wrong-user-fixture"
	badPin := n
	badPin.Name, badPin.Listen = "wrong-pin", net.JoinHostPort("127.0.0.1", itoa(reserveTCPPort(t)))
	badPin.Settings = cloneSettings(settings)
	badPin.Settings["certificate_sha256"] = strings.Repeat("0", 64)
	cfg, err := json.Marshal(clientcore.Config{Version: 1, Nodes: []clientcore.Node{n, badAuth, badPin}})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	path := filepath.Join(root, "core.json")
	if err := os.WriteFile(path, cfg, 0600); err != nil {
		t.Fatal(err)
	}
	stopCore := hy3InteropProcess(t, binary, "--config", path)
	for _, node := range []clientcore.Node{n, badAuth, badPin} {
		hy3InteropReady(t, node.Listen)
		conn, err := net.DialTimeout("tcp", node.Listen, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		if err := socks5.WriteAuthRequest(conn, socks5.AuthRequest{Methods: []byte{socks5.AuthTypeUsernamePassword}}); err != nil {
			t.Fatal(err)
		}
		reader := bufio.NewReader(conn)
		response, err := socks5.ReadAuthResponse(reader)
		if err != nil || response.Method != socks5.AuthTypeUsernamePassword {
			t.Fatal("本地认证方法未就绪", err)
		}
		if err := socks5.WriteUsernamePasswordAuthRequest(conn, socks5.UsernamePasswordAuthRequest{Username: node.Username, Password: node.Password}); err != nil {
			t.Fatal(err)
		}
		auth, err := socks5.ReadUsernamePasswordAuthResponse(reader)
		_ = conn.Close()
		if err != nil || auth.Status != socks5.UsernamePasswordStatusSuccess {
			t.Fatal("本地认证未就绪", err)
		}
	}
	mixed, controller := reserveTCPPort(t), reserveTCPPort(t)
	config := fmt.Sprintf("mixed-port: %d\nexternal-controller: 127.0.0.1:%d\nallow-lan: false\nmode: rule\nlog-level: warning\nproxies:\n", mixed, controller)
	for _, node := range []clientcore.Node{n, badAuth, badPin} {
		config += fmt.Sprintf("  - {name: %s, type: socks5, server: 127.0.0.1, port: %d, username: %s, password: %s, udp: true}\n", node.Name, mustPort(t, node.Listen), node.Username, node.Password)
	}
	config += "proxy-groups:\n  - {name: fixture-group, type: select, proxies: [hy3-fixture, DIRECT]}\nrules:\n  - MATCH,fixture-group\n"
	path = filepath.Join(root, "mihomo.yaml")
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	_ = hy3InteropProcess(t, mihomo, "-d", root, "-f", path)
	mixedAddr := net.JoinHostPort("127.0.0.1", itoa(mixed))
	hy3InteropReady(t, mixedAddr)
	api := "http://127.0.0.1:" + itoa(controller)
	hy3InteropReady(t, "127.0.0.1:"+itoa(controller))
	client := &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{Proxy: nil}}
	defer client.CloseIdleConnections()
	for _, name := range []string{"hy3-fixture", "wrong-auth", "wrong-pin", "DIRECT"} {
		res, err := client.Get(api + "/proxies/" + name + "/delay?timeout=4000&url=" + url.QueryEscape(target.URL))
		if err != nil {
			t.Fatal("真实测速请求失败", err)
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, 4096))
		_ = res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		wantSuccess := name == "hy3-fixture" || name == "DIRECT"
		if (res.StatusCode == http.StatusOK) != wantSuccess {
			t.Fatalf("测速 %s status=%d", name, res.StatusCode)
		}
		if wantSuccess {
			var result struct {
				Delay *int `json:"delay"`
			}
			if json.Unmarshal(body, &result) != nil || result.Delay == nil {
				t.Fatal("缺少真实 delay 结果")
			}
			t.Logf("%s delay=%dms", name, *result.Delay)
		}
	}
	proxy := hy3InteropSocks(t, mixedAddr)
	defer proxy.Close()
	c, err := proxy.DialTCP(ctx, M.ParseSocksaddr(upload))
	if err != nil {
		t.Fatal(err)
	}
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(c, "upload-fixture"); err != nil {
		t.Fatal(err)
	}
	if err := c.(interface{ CloseWrite() error }).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(c)
	_ = c.Close()
	if err != nil || string(b) != "reply:upload-fixture" {
		t.Fatalf("真实 Mihomo 半关闭失败: %q %v", b, err)
	}
	pc, err := proxy.ListenUDP(ctx, M.ParseSocksaddr("0.0.0.0:0"))
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	_ = pc.SetReadDeadline(time.Now().Add(5 * time.Second))
	for _, size := range []int{64, 1200, 3000} {
		payload := bytes.Repeat([]byte{0x47}, size)
		if _, err := pc.WriteTo(payload, udp.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		data := make([]byte, 4096)
		size, addr, err := pc.ReadFrom(data)
		if err != nil || !bytes.Equal(data[:size], payload) || addr.String() != udp.LocalAddr().String() {
			t.Fatal("真实 Mihomo UDP 往返失败", err)
		}
	}
	stopCore()
	requestCtx, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	// Mihomo SOCKS 入站会先回复本地 success，再连接上游；握手成功不是出口成功。
	// 必须写入实际请求并发送 FIN，确认不会从 DIRECT 等其它出口收到目标响应。
	if failed, err := proxy.DialTCP(requestCtx, M.ParseSocksaddr(upload)); err == nil {
		// 固定验证的 Mihomo v1.19.33 有 5 秒上游拨号重试期限，另留 3 秒收尾余量。
		_ = failed.SetDeadline(time.Now().Add(8 * time.Second))
		_, _ = io.WriteString(failed, "must-not-bypass")
		_ = failed.(interface{ CloseWrite() error }).CloseWrite()
		data, readErr := io.ReadAll(io.LimitReader(failed, 4096))
		_ = failed.Close()
		if timeout, ok := readErr.(net.Error); ok && timeout.Timeout() {
			t.Fatal("核心退出后请求只超时，未及时终止")
		}
		if len(data) != 0 {
			t.Fatal("核心退出后仍收到目标数据，疑似绕行")
		}
	}
	res, err := client.Get(api + "/proxies/hy3-fixture/delay?timeout=3000&url=" + url.QueryEscape(target.URL))
	if err != nil {
		t.Fatal("核心退出后的测速请求失败", err)
	}
	_ = res.Body.Close()
	if res.StatusCode == http.StatusOK {
		t.Fatal("核心退出后测速仍报告成功")
	}
	res, err = client.Get(api + "/proxies/fixture-group")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var group struct {
		Now string `json:"now"`
	}
	if json.NewDecoder(res.Body).Decode(&group) != nil || group.Now != "hy3-fixture" {
		t.Fatal("失败后擅自改变了手动选择")
	}
}

func cloneSettings(src map[string]any) map[string]any {
	result := make(map[string]any, len(src))
	for key, value := range src {
		result[key] = value
	}
	return result
}

func hy3InteropSocks(t *testing.T, addr string) outbound.Outbound {
	t.Helper()
	out, err := outbound.New(outbound.Options{Type: "socks5", Settings: map[string]any{"server": "127.0.0.1", "server_port": mustPort(t, addr)}, Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
