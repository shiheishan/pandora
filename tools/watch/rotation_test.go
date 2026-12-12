package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWatchRefreshAfterRotation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "proxies: [{name: test, type: vless, uuid: new}]")
	}))
	defer srv.Close()
	cfg := &Config{fileConfig: fileConfig{NodeSubscription: "probe", Subscriptions: []SubTarget{{Name: "probe", URL: srv.URL}}}}
	m := monitor{cfg: cfg, p: &prober{cfg: cfg, client: newHTTPClient()}, nodes: []map[string]any{{"uuid": "old"}}}
	if got := m.freshNodes(t.Context()); len(got) != 1 || got[0]["uuid"] != "new" {
		t.Fatal("放量真连没有换用新订阅")
	}
	srv.Close()
	if len(m.freshNodes(t.Context())) != 0 || len(m.nodes) != 0 {
		t.Fatal("拉取失败仍在用旧订阅")
	}
}
