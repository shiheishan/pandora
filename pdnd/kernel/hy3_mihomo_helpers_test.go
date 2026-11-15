//go:build interop_mihomo

package kernel

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/clientcore"
)

// 用真实 CLI 导入，返回的凭据仅交给配置文件，不输出到测试日志。
func hy3InteropImport(t *testing.T, binary, mode string, node clientcore.Node) clientcore.Node {
	t.Helper()
	s := node.Settings
	format := "mihomo"
	input := map[string]any{"name": node.Name, "type": node.Type, "server": s["server"], "port": s["server_port"], "password": s["password"], "skip-cert-verify": true, "udp": true}
	if mode == "singbox-input" {
		format = "sing-box"
		input = map[string]any{"tag": node.Name, "type": node.Type, "server": s["server"], "server_port": s["server_port"], "password": s["password"], "tls": map[string]any{"enabled": true, "insecure": true}}
	}
	if node.Type != "hy3" {
		nameKey := "name"
		if format == "sing-box" {
			nameKey = "tag"
		}
		input = map[string]any{nameKey: node.Name, "type": node.Type, "pandora": map[string]any{"version": 1, "settings": s}}
	}
	b, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "--import-node", format)
	cmd.Stdin = bytes.NewReader(b)
	b, err = cmd.Output()
	if err != nil {
		t.Fatal("隔离进程单节点导入失败", err)
	}
	var imported struct {
		Name     string         `json:"name"`
		Type     string         `json:"type"`
		Settings map[string]any `json:"settings"`
	}
	if json.Unmarshal(b, &imported) != nil || imported.Name != node.Name || imported.Type != node.Type {
		t.Fatal("隔离进程导入结果错误")
	}
	node.Settings = imported.Settings
	return node
}

func hy3InteropProcess(t *testing.T, bin string, args ...string) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, bin, args...)
	log, err := os.Create(filepath.Join(t.TempDir(), "process.log"))
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		cancel()
		_ = log.Close()
		t.Fatal(err)
	}
	stop := sync.OnceFunc(func() {
		cancel()
		_ = cmd.Wait()
		_ = log.Close()
		if t.Failed() {
			b, _ := os.ReadFile(log.Name())
			// 只有虚构配置和回环地址；仍限制失败日志大小。
			if len(b) > 8192 {
				b = b[len(b)-8192:]
			}
			t.Logf("隔离测试进程日志: %s", b)
		}
	})
	t.Cleanup(stop)
	return stop
}

func hy3InteropReady(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("隔离进程监听未就绪")
}

func hy3InteropUDP(t *testing.T) net.PacketConn {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	go func() {
		b := make([]byte, 4096)
		for {
			n, addr, err := pc.ReadFrom(b)
			if err != nil {
				return
			}
			if _, err := pc.WriteTo(b[:n], addr); err != nil {
				return
			}
		}
	}()
	return pc
}

func hy3InteropHalfClose(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(5 * time.Second))
				b, err := io.ReadAll(io.LimitReader(c, 4096))
				if err == nil {
					_, _ = c.Write(append([]byte("reply:"), b...))
				}
			}()
		}
	}()
	return ln.Addr().String()
}
