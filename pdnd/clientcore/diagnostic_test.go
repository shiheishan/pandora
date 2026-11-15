package clientcore

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/outbound"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/protocol/socks"
)

// 同节点同类诊断每秒只报一次，省略的条数随下一条带出；不同节点、不同类别互不影响。
func TestDiagnosticLimiterSuppressesBursts(t *testing.T) {
	now := time.Unix(1000, 0)
	l := diagnosticLimiter{now: func() time.Time { return now }}
	a, b := diagnosticKey{0, "upstream_connect_failed"}, diagnosticKey{1, "upstream_connect_failed"}
	if ok, n := l.allow(a); !ok || n != 0 {
		t.Fatalf("首条应放行: %v %d", ok, n)
	}
	for i := 0; i < 5; i++ {
		now = now.Add(100 * time.Millisecond)
		if ok, _ := l.allow(a); ok {
			t.Fatal("一秒内的同类诊断应省略")
		}
	}
	if ok, _ := l.allow(b); !ok {
		t.Fatal("别的节点不受影响")
	}
	if ok, _ := l.allow(diagnosticKey{0, "upstream_tls_failed"}); !ok {
		t.Fatal("别的类别不受影响")
	}
	now = now.Add(500 * time.Millisecond)
	if ok, n := l.allow(a); !ok || n != 5 {
		t.Fatalf("过了间隔应放行并带出省略 5 条: %v %d", ok, n)
	}
	now = now.Add(2 * time.Second)
	if ok, n := l.allow(a); !ok || n != 0 {
		t.Fatalf("没有省略时不带计数: %v %d", ok, n)
	}
}

// 真实连接下连续认证失败只报一条；JSON 里没有省略时不出现 suppressed。
func TestDiagnosticBurstFromRealConnections(t *testing.T) {
	_, n := startNode(t, false)
	events := make(chan Diagnostic, 16)
	r, err := Start(context.Background(), Config{Version: 1, Nodes: []Node{n}}, Options{
		Dialer: outbound.NewDirect("network", "", nil), OnDiagnostic: func(d Diagnostic) { events <- d },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for i := 0; i < 5; i++ {
		c, err := net.DialTimeout("tcp", r.Addresses()[0], time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = socks.ClientHandshake5(c, 1, M.ParseSocksaddr("example.test:80"), n.Username, "wrong-fixture")
		_ = c.Close()
	}
	first := <-events
	if b, _ := json.Marshal(first); first.Code != "local_auth_failed" || strings.Contains(string(b), "suppressed") {
		t.Fatalf("首条诊断不符: %s", b)
	}
	select {
	case extra := <-events:
		t.Fatalf("一秒内不应再报: %+v", extra)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestDiagnosticRealFailures(t *testing.T) {
	for _, kind := range []string{"local_auth_failed", "upstream_auth_failed", "upstream_tls_failed"} {
		t.Run(kind, func(t *testing.T) {
			_, n := startNode(t, false)
			if kind == "upstream_auth_failed" {
				n.Settings["password"] = "secret-fixture-invalid"
			}
			if kind == "upstream_tls_failed" {
				n.Settings["certificate_sha256"] = strings.Repeat("0", 64)
			}
			events := make(chan Diagnostic, 8)
			r, err := Start(context.Background(), Config{Version: 1, Nodes: []Node{n}}, Options{
				Dialer: outbound.NewDirect("network", "", nil), OnDiagnostic: func(d Diagnostic) { events <- d },
			})
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			c, err := net.DialTimeout("tcp", r.Addresses()[0], time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(5 * time.Second))
			password := n.Password
			if kind == "local_auth_failed" {
				password = "secret-fixture-invalid"
			}
			if _, err := socks.ClientHandshake5(c, 1, M.ParseSocksaddr("example.test:80"), n.Username, password); err == nil {
				t.Fatal("失败请求被接受")
			}
			select {
			case event := <-events:
				if event.Code != kind || event.Node != 0 {
					t.Fatalf("错误类别不符: %+v", event)
				}
				b, err := json.Marshal(event)
				if err != nil || strings.Contains(string(b), "fixture") || strings.Contains(string(b), "example.test") {
					t.Fatal("诊断包含现场输入", err)
				}
			case <-time.After(time.Second):
				t.Fatal("未报告失败")
			}
		})
	}
}
