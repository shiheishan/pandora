package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// 定时运行打卡：只认 /run/<打卡令牌>，心跳令牌与打卡令牌互不通用（开发项目的 orb 拿到的令牌不能冒充生产机心跳）；
// 过了两个周期加 10 分钟没打卡才报，打一次卡就恢复；every=0 把这个运行撤掉、不留一条永远异常的记录
func TestRunCheckIn(t *testing.T) {
	hbToken, runToken := strings.Repeat("h", 40), strings.Repeat("r", 40)
	dir := t.TempDir()
	hb := newHBServer(hbToken, runToken, dir)
	t0 := time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)
	recv := t0
	hb.now = func() time.Time { return recv }
	srv := httptest.NewServer(hb)
	defer srv.Close()
	post := func(path, body string) int {
		t.Helper()
		resp, err := http.Post(srv.URL+path, "application/x-www-form-urlencoded", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	// 令牌不通用，别的路径 404
	for _, path := range []string{"/run/" + hbToken, "/hb/" + runToken, "/run/" + runToken + "/x", "/run/"} {
		if c := post(path, "job=patrol&every=30&status=ok&problems=0"); c != 404 {
			t.Fatalf("%s got %d, want 404", strings.NewReplacer(hbToken, "<hb>", runToken, "<run>").Replace(path), c)
		}
	}
	for _, body := range []string{"job=Patrol&every=30", "job=patrol", "job=patrol&every=-1", "job=patrol&every=10081", "job=a/b&every=30", "every=30"} {
		if c := post("/run/"+runToken, body); c != 400 {
			t.Fatalf("%q got %d, want 400", body, c)
		}
	}
	if c := post("/run/"+runToken, "job=patrol&every=30"); c != 204 {
		t.Fatalf("check-in got %d", c)
	}
	recv = t0.Add(20 * time.Minute)
	if c := post("/run/"+runToken, "job=errors&every=60"); c != 204 {
		t.Fatalf("check-in got %d", c)
	}
	// 心跳那一头不受影响，也读不到打卡
	if c := post("/hb/"+hbToken, "status=ok&problems=0"); c != 204 {
		t.Fatalf("heartbeat got %d", c)
	}
	resp, err := http.Get(srv.URL + "/hb/" + hbToken)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(body), "patrol") {
		t.Fatalf("heartbeat reader must not see check-ins: %s", body)
	}

	now := t0
	p := &prober{cfg: &Config{HeartbeatBase: srv.URL, RunToken: runToken}, client: newHTTPClient(), now: func() time.Time { return now }}
	ctx := context.Background()
	states := func() map[string]result {
		t.Helper()
		rs, keep := p.runsCheck(ctx)
		if keep == nil {
			t.Fatalf("read failed: %+v", rs)
		}
		out := map[string]result{}
		for _, r := range rs {
			if !keep[r.Key] || r.Kind != "run" {
				t.Fatalf("result outside keep or wrong kind: %+v", r)
			}
			out[r.Key] = r
		}
		return out
	}
	// patrol 每 30 分钟：打卡后 70 分钟整（两个周期加 10 分钟）还不报，71 分钟报；errors 每 60 分钟、晚 20 分钟打的卡，照样正常
	now = t0.Add(70 * time.Minute)
	if got := states(); got["run"].State != stateOK || got["run:patrol"].State != stateOK || got["run:errors"].State != stateOK || len(got) != 3 {
		t.Fatalf("at 70 min all must be ok: %+v", got)
	}
	now = t0.Add(71 * time.Minute)
	got := states()
	if r := got["run:patrol"]; r.State != stateDown || r.Need != 1 || !strings.Contains(r.Name, "巡检兜底") ||
		!strings.Contains(r.Message, "71 分钟没打卡") || !strings.Contains(r.Message, "每 30 分钟") {
		t.Fatalf("patrol must be down at 71 min: %+v", r)
	}
	if r := got["run:errors"]; r.State != stateOK {
		t.Fatalf("errors (every 60, checked in at +20) must still be ok: %+v", r)
	}
	// 再打一次卡就恢复；周期改成 360 分钟后按新周期算
	recv = now
	post("/run/"+runToken, "job=patrol&every=360")
	now = recv.Add(12 * time.Hour)
	if r := states()["run:patrol"]; r.State != stateOK {
		t.Fatalf("every 360: 12 h old check-in must be ok: %+v", r)
	}
	now = recv.Add(12*time.Hour + 11*time.Minute)
	if r := states()["run:patrol"]; r.State != stateDown {
		t.Fatalf("every 360: must be down after 12 h 11 min: %+v", r)
	}
	// 重启后读回
	if got := newHBServer(hbToken, runToken, dir).runs; got["patrol"].Every != 360 || !got["errors"].At.Equal(t0.Add(20*time.Minute)) {
		t.Fatalf("check-ins not persisted: %+v", got)
	}
	// 撤掉：记录没了，监控把这一项从状态里删掉（不算恢复、不推送）
	if c := post("/run/"+runToken, "job=patrol&every=0"); c != 204 {
		t.Fatalf("retire got %d", c)
	}
	if got := states(); len(got) != 2 || got["run:errors"].Key == "" {
		t.Fatalf("retired job must disappear: %+v", got)
	}

	// 没配打卡令牌的接收端：整条路 404
	off := httptest.NewServer(newHBServer(hbToken, "", t.TempDir()))
	defer off.Close()
	resp, err = http.Post(off.URL+"/run/", "application/x-www-form-urlencoded", strings.NewReader("job=patrol&every=30"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("receiver without run token got %d", resp.StatusCode)
	}
	// 监控读不到（两个应用的令牌不一样）：连续 3 次才报，且不动已有的各项
	p.cfg.RunToken = strings.Repeat("x", 40)
	rs, keep := p.runsCheck(ctx)
	if keep != nil || len(rs) != 1 || rs[0].Key != "run" || rs[0].State != stateDown || rs[0].Need != 3 || !strings.Contains(rs[0].Message, "404") {
		t.Fatalf("unreadable check-ins: %+v keep=%v", rs, keep)
	}
}

// 接收端最多记 20 个运行：令牌漏了也撑不大状态文件；已有的照常打卡
func TestRunCheckInJobCap(t *testing.T) {
	runToken := strings.Repeat("r", 40)
	srv := httptest.NewServer(newHBServer(strings.Repeat("h", 40), runToken, t.TempDir()))
	defer srv.Close()
	post := func(job string) int {
		resp, err := http.Post(srv.URL+"/run/"+runToken, "application/x-www-form-urlencoded", strings.NewReader("job="+job+"&every=5"))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for i := range maxRunJobs {
		if c := post("job-" + string(rune('a'+i))); c != 204 {
			t.Fatalf("job %d got %d", i, c)
		}
	}
	if c := post("one-more"); c != 400 {
		t.Fatalf("job over the cap got %d", c)
	}
	if c := post("job-a"); c != 204 {
		t.Fatalf("known job at the cap got %d", c)
	}
}

// 走一遍监控的 tick：没打卡推一条 run 告警，打卡后推恢复；撤掉的运行从状态里消失且不推
func TestMonitorPushesMissedRun(t *testing.T) {
	hbToken, runToken := strings.Repeat("h", 40), strings.Repeat("r", 40)
	hb := newHBServer(hbToken, runToken, t.TempDir())
	t0 := time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)
	now := t0
	hb.now = func() time.Time { return now }
	srv := httptest.NewServer(hb)
	defer srv.Close()
	control := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	defer control.Close()
	checkIn := func(body string) {
		t.Helper()
		resp, err := http.Post(srv.URL+"/run/"+runToken, "application/x-www-form-urlencoded", strings.NewReader(body))
		if err != nil || resp.StatusCode != 204 {
			t.Fatalf("check-in %q: %v %v", body, err, resp)
		}
		resp.Body.Close()
	}
	cfg := &Config{HeartbeatBase: srv.URL, RunToken: runToken, ControlURL: control.URL, DataDir: t.TempDir()}
	m, err := newMonitor(cfg)
	if err != nil {
		t.Fatal(err)
	}
	m.now = func() time.Time { return now }
	m.p.now = m.now
	ctx := context.Background()
	flips := func() []string {
		var out []string
		for _, e := range m.st.Events {
			if e.Kind == "run" {
				out = append(out, e.Check+" "+e.Previous+"→"+e.State)
			}
		}
		return out
	}

	checkIn("job=patrol&every=30")
	checkIn("job=errors&every=60")
	m.tick(ctx)
	if cs := m.st.Checks["run:patrol"]; cs == nil || cs.State != stateOK || len(flips()) != 0 {
		t.Fatalf("fresh check-in: %+v %v", cs, flips())
	}
	now = t0.Add(75 * time.Minute)
	m.tick(ctx)
	if got := flips(); len(got) != 1 || got[0] != "run:patrol ok→down" {
		t.Fatalf("missed patrol must flip once: %v", got)
	}
	if strings.Contains(m.st.Events[len(m.st.Events)-1].Message, runToken) {
		t.Fatal("alert carries the token")
	}
	checkIn("job=patrol&every=30")
	now = now.Add(6 * time.Minute)
	m.tick(ctx)
	if got := flips(); len(got) != 2 || got[1] != "run:patrol down→ok" {
		t.Fatalf("check-in must recover: %v", got)
	}
	checkIn("job=errors&every=0")
	now = now.Add(6 * time.Minute)
	m.tick(ctx)
	if m.st.Checks["run:errors"] != nil || len(flips()) != 2 {
		t.Fatalf("retired job must vanish silently: %+v %v", m.st.Checks["run:errors"], flips())
	}
}

// 状态文件坏了（内容是 null、半截 JSON）照样收打卡：null 会把 map 解成 nil，往里写就 panic
func TestRunCheckInSurvivesBadStateFile(t *testing.T) {
	runToken := strings.Repeat("r", 40)
	for _, content := range []string{"null", `{"patrol":{"at":"2026-12-20T03:00:00Z","ev`, ""} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "runs.json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(newHBServer(strings.Repeat("h", 40), runToken, dir))
		resp, err := http.Post(srv.URL+"/run/"+runToken, "application/x-www-form-urlencoded", strings.NewReader("job=patrol&every=30"))
		if err != nil {
			srv.Close()
			t.Fatalf("state file %q: check-in failed: %v", content, err)
		}
		resp.Body.Close()
		srv.Close()
		if resp.StatusCode != 204 {
			t.Fatalf("state file %q: check-in got %d", content, resp.StatusCode)
		}
		if got := newHBServer(strings.Repeat("h", 40), runToken, dir).runs; got["patrol"].Every != 30 {
			t.Fatalf("state file %q: check-in not persisted: %+v", content, got)
		}
	}
}

// 两条日程同一分钟触发、同时来打卡：落盘的要是最后的全集，不能被先生成的旧快照盖掉（重启后会把打过卡的当成没打）
func TestRunCheckInConcurrentPersist(t *testing.T) {
	runToken := strings.Repeat("r", 40)
	for round := range 40 {
		dir := t.TempDir()
		srv := httptest.NewServer(newHBServer(strings.Repeat("h", 40), runToken, dir))
		var wg sync.WaitGroup
		for i := range maxRunJobs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				resp, err := http.Post(srv.URL+"/run/"+runToken, "application/x-www-form-urlencoded", strings.NewReader("job=job-"+string(rune('a'+i))+"&every=5"))
				if err == nil {
					resp.Body.Close()
				}
			}()
		}
		wg.Wait()
		srv.Close()
		if got := newHBServer(strings.Repeat("h", 40), runToken, dir).runs; len(got) != maxRunJobs {
			t.Fatalf("round %d: %d of %d concurrent check-ins on disk", round, len(got), maxRunJobs)
		}
	}
}
