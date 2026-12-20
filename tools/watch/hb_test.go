package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// 节点轮次 12-19 撤掉：还没升级的面板机照旧带 gate、round、progress 等字段发心跳（12-12 生产一次带了 100 台的 gate_server），
// 这些心跳要照收，只按 status、errs 等现行字段告警，不再出健康闸与收轮告警；轮次用过的 /watch、/nodes 一律 404；
// 旧状态文件里留下的健康闸一项启动时删掉、不推恢复
func TestLegacyRoundHeartbeatAcceptedAndIgnored(t *testing.T) {
	token := strings.Repeat("g", 40)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	hb := newHBServer(token, "", t.TempDir())
	hb.now = func() time.Time { return now }
	hbs := httptest.NewServer(hb)
	defer hbs.Close()
	send := func(method, path string, v url.Values) int {
		t.Helper()
		req, _ := http.NewRequest(method, hbs.URL+path, strings.NewReader(v.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for _, sub := range []string{"/watch", "/nodes", "/nodes?scope=1"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			if c := send(method, "/hb/"+token+sub, url.Values{"until": {"1"}, "results": {"a\t1\tok"}}); c != 404 {
				t.Fatalf("%s %s got %d", method, sub, c)
			}
		}
	}

	var pushed []string
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if isPing(body) {
			return
		}
		var a Alert
		_ = json.Unmarshal(body, &a)
		for _, c := range a.Changes {
			pushed = append(pushed, c.Kind+" "+c.Previous+"→"+c.State)
		}
	}))
	defer hook.Close()
	ctl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ctl.Close()
	dir := t.TempDir()
	old := `{"checks":{"gate":{"kind":"gate","name":"节点轮次健康闸","state":"down","alerted":true,"gate_incident":{"Bad":true}}},"round_woken":"v2026.12.1"}`
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := newMonitor(&Config{ControlURL: ctl.URL, HeartbeatBase: hbs.URL, HeartbeatToken: token, WebhookURL: hook.URL, WebhookSecret: "s", DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	m.now = func() time.Time { return now }
	m.p.now = m.now
	if m.st.Checks["gate"] != nil || m.st.downCount() != 0 {
		t.Fatalf("leftover gate check must be dropped: %+v", m.st.Checks)
	}

	ids := make([]string, 100)
	for i := range ids {
		ids[i] = fmt.Sprintf("0190a0b1-0000-7000-8000-%012d", i+1)
	}
	step := func(v url.Values, want ...string) {
		t.Helper()
		if c := send(http.MethodPost, "/hb/"+token, v); c != 204 {
			t.Fatalf("legacy heartbeat %v got %d", v, c)
		}
		pushed = nil
		m.due = map[string]time.Time{}
		m.tick(context.Background())
		if !slices.Equal(pushed, want) {
			t.Fatalf("heartbeat gate=%q round=%q: pushed %v, want %v", v.Get("gate"), v.Get("round"), pushed, want)
		}
		now = now.Add(10 * time.Minute)
	}
	// 旧巡检在轮次暂停时的整条心跳（含旧探测站认为形状不对的值）：只按 status 推心跳异常与新报错
	step(url.Values{"status": {"alert"}, "problems": {"1"}, "gate": {"hold"}, "gate_server": {strings.Join(ids, ",")},
		"gate_count": {"x"}, "gate_recheck": {"1"}, "gate_only": {"1"}, "round": {"v2026.12.1"}, "progress": {"v1,9,x"},
		"errs": {"err-0123456789ab"}, "freeze": {"rollback-failed,v2026.12.2,20261212T010000Z-77"}},
		"errors ok→down", "heartbeat unknown→down")
	step(url.Values{"status": {"ok"}, "problems": {"0"}, "gate": {"ok"}, "round": {"v2026.12.2"}, "progress": {"v2026.12.2,3,0,1797071921"}},
		"heartbeat down→ok")
	step(url.Values{"status": {"ok"}, "problems": {"0"}, "gate": {"bad"}, "gate_server": {ids[0]}})
	for key, cs := range m.st.Checks {
		if cs.Kind == "gate" || cs.Kind == "round" {
			t.Fatalf("legacy fields must not add checks: %v", key)
		}
	}
	// 回读的心跳里没有旧字段
	resp, err := http.Get(hbs.URL + "/hb/" + token)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(body), "gate") || strings.Contains(string(body), ids[0]) {
		t.Fatalf("stored heartbeat keeps legacy fields: %s", body)
	}
}
