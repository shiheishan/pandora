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
