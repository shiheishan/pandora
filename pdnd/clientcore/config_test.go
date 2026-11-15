package clientcore

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/outbound"
)

func TestConfigBounds(t *testing.T) {
	_, n := startNode(t, false)
	cases := map[string]Node{}
	bad := n
	bad.Listen = "0.0.0.0:12345"
	cases["wildcard"] = bad
	bad = n
	bad.Listen = "localhost:12345"
	cases["hostname"] = bad
	bad = n
	bad.Password = ""
	cases["no auth"] = bad
	bad = n
	bad.Type = "unsupported"
	cases["unsupported"] = bad
	for name, node := range cases {
		t.Run(name, func(t *testing.T) {
			b, _ := json.Marshal(Config{Version: 1, Nodes: []Node{node}})
			if _, err := Decode(strings.NewReader(string(b))); err == nil {
				t.Fatal("接受了不安全的配置")
			}
		})
	}
	valid, _ := json.Marshal(Config{Version: 1, Nodes: []Node{n}})
	for _, s := range []string{string(valid) + ` {}`, `{"version":1,"version":2,"nodes":[]}`, `{"version":1,"nodes":[{"settings":{"password":"a","password":"b"}}]}`, `{"version":1,"nodes":[],"unknown":true}`, strings.Repeat("x", (1<<20)+1)} {
		if _, err := Decode(strings.NewReader(s)); err == nil {
			t.Fatal("非法配置被接受")
		}
	}
	if _, err := Decode(strings.NewReader(string(valid))); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeShutdownSilentAndDuplicatePort(t *testing.T) {
	_, n := startNode(t, false)
	r, err := Start(context.Background(), Config{Version: 1, Nodes: []Node{n}}, Options{Dialer: outbound.NewDirect("network", "", nil)})
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.Dial("tcp", r.Addresses()[0])
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	done := make(chan struct{})
	go func() { _ = r.Close(); _ = r.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("静默握手未被关闭")
	}
	n.Listen = r.Addresses()[0]
	another := n
	another.Name = "duplicate"
	if _, err := Start(context.Background(), Config{Version: 1, Nodes: []Node{n, another}}, Options{Dialer: outbound.NewDirect("network", "", nil)}); err == nil {
		t.Fatal("重复端口应整体启动失败")
	}
	// 失败路径必须释放先绑定的监听。
	ln, err := net.Listen("tcp", n.Listen)
	if err != nil {
		t.Fatal("启动失败泄漏监听", err)
	}
	_ = ln.Close()
}
