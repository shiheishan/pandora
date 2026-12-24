package service

import (
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	plog "github.com/aegispanel/aegis/internal/pkg/log"
)

func TestSanitizeProbePath(t *testing.T) {
	cases := map[string]string{
		"/.env":                                 "/.env",
		"/wp-login.php?x=1":                     "/wp-login.php",
		"/a1b2c3d4e5f6/Tok_en-abcdefghijklmnop": "/***/***",
		"/deadbeef12/x":                         "/***/x",
		"/admin/长路径":                            "/admin/???",
		"/a/b/c/d/e/f/g/h":                      "/a/b/c/d/e/f/…",
		"":                                      "/",
		"/" + strings.Repeat("z", 15) + "/phpinfo": "/" + strings.Repeat("z", 15) + "/phpinfo",
	}
	for in, want := range cases {
		if got := sanitizeProbePath(in); got != want {
			t.Errorf("%q → %q，要 %q", in, got, want)
		}
	}
	long := sanitizeProbePath("/" + strings.Repeat("a.", 25) + "/" + strings.Repeat("b.", 20) + "/" + strings.Repeat("c.", 20) + "/" + strings.Repeat("d.", 20))
	if len(long) > probePathMax {
		t.Errorf("过长：%d", len(long))
	}
	// 截断点正好落在段尾「…」的 3 个字节中间：要退到字符边界，不能留下非法 UTF-8（库会整批拒收）
	cut := sanitizeProbePath("/" + strings.Repeat("x", 35) + ".a" + strings.Repeat("/"+strings.Repeat("y.", 25), 5))
	if !utf8.ValidString(cut) || len(cut) > probePathMax {
		t.Errorf("截断后不是合法 UTF-8 或过长：%q", cut)
	}
}

func TestProbeUAClass(t *testing.T) {
	cases := map[string]string{
		"":                           "empty",
		"curl/8.1":                   "curl",
		"Mozilla/5.0 zgrab/0.x":      "zgrab",
		"Mozilla/5.0 (X11) Firefox":  "browser",
		"somethingelse":              "other",
		"Go-http-client/1.1":         "go-http-client",
		"Mozilla/5.0 (compatible; )": "browser",
	}
	for in, want := range cases {
		if got := probeUAClass(in); got != want {
			t.Errorf("%q → %q，要 %q", in, got, want)
		}
	}
}

func TestProbeFlushAndReport(t *testing.T) {
	e := newPGEnv(t)
	for i := 0; i < 3; i++ {
		e.svc.NoteProbe(e.ctx, "203.0.113.7", "curl/8", "/.env")
	}
	e.svc.NoteProbe(e.ctx, "203.0.113.8", "Mozilla/5.0", "/.env")
	e.svc.NoteProbe(e.ctx, "203.0.113.7", "curl/8", "/a1b2c3d4e5f6a7b8/secret-token-abcdefghij")
	e.svc.flushProbes(e.ctx)
	// 再来一批：次数累加
	e.svc.NoteProbe(e.ctx, "203.0.113.9", "curl/8", "/.env")
	e.svc.flushProbes(e.ctx)

	r, err := e.svc.ProbeReportOf(e.ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if r.Hits != 6 || len(r.Rows) != 2 {
		t.Fatalf("合计 %d 条 %d 行：%+v", r.Hits, len(r.Rows), r)
	}
	top := r.Rows[0]
	if top.Path != "/.env" || top.Hits != 5 || len(top.Classes) != 2 || top.Classes[0].Name != "curl" || top.Classes[0].N != 4 {
		t.Fatalf("头部路径：%+v", top)
	}
	if r.Rows[1].Path != "/***/***" {
		t.Fatalf("令牌形状的段该打码：%q", r.Rows[1].Path)
	}
	if _, err := e.svc.ProbeReportOf(e.ctx, 0); err == nil {
		t.Fatal("days=0 该报错")
	}
}

// 当天新增到上限后，扫描器每 10 秒一批的新路径照样丢弃，但只记一条 info，不再每批一条 warn（生产每小时报错分组里刷屏过）。
func TestProbeDailyCapLogsOnce(t *testing.T) {
	e := newPGEnv(t)
	core, logs := observer.New(zap.InfoLevel)
	ctx := plog.With(e.ctx, zap.New(core))
	for i := 0; i < probeMaxPathsPerDay; i++ {
		e.svc.NoteProbe(ctx, "203.0.113.7", "curl/8", "/p"+strconv.Itoa(i))
	}
	e.svc.flushProbes(ctx)
	for batch := 0; batch < 3; batch++ {
		e.svc.NoteProbe(ctx, "203.0.113.7", "curl/8", "/p0")
		e.svc.NoteProbe(ctx, "203.0.113.7", "curl/8", "/x"+strconv.Itoa(batch))
		e.svc.flushProbes(ctx)
	}
	if w := logs.FilterLevelExact(zap.WarnLevel).All(); len(w) != 0 {
		t.Fatalf("到上限是设计内的丢弃，不该记 warn：%+v", w)
	}
	capped := logs.FilterMessageSnippet("到上限").All()
	if len(capped) != 1 || capped[0].ContextMap()["dropped"] != int64(1) {
		t.Fatalf("当天该只记一条到上限的 info（dropped=1）：%+v", capped)
	}
	r, err := e.svc.ProbeReportOf(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r.Hits != probeMaxPathsPerDay+3 {
		t.Fatalf("已有路径照常累加、新路径丢弃，合计该是 %d：%d", probeMaxPathsPerDay+3, r.Hits)
	}
}

// 同一路径的两次记录到达缓冲的先后与各自取的时间可以反过来：NoteProbe 在拿锁前取时间，两个并发请求谁先拿到锁不定，
// 挂钟回拨也一样。之前首次取先到的、最近取后到的，last 早于 first 撞 last_at >= first_at 的 CHECK，整批落库失败（生产 12-24）。
func TestProbeOutOfOrderTimesStillFlush(t *testing.T) {
	e := newPGEnv(t)
	t0 := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	at := []time.Time{t0.Add(2 * time.Second), t0, t0.Add(time.Second)}
	i := 0
	e.svc.now = func() time.Time { v := at[i%len(at)]; i++; return v }
	core, logs := observer.New(zap.WarnLevel)
	ctx := plog.With(e.ctx, zap.New(core))
	e.svc.NoteProbe(ctx, "203.0.113.7", "curl/8", "/.env")
	e.svc.NoteProbe(ctx, "203.0.113.8", "curl/8", "/.env")
	e.svc.NoteProbe(ctx, "203.0.113.9", "curl/8", "/phpinfo")
	e.svc.flushProbes(ctx)
	for _, w := range logs.All() {
		t.Fatalf("落库不该失败：%s %v", w.Message, w.ContextMap())
	}

	r, err := e.svc.ProbeReportOf(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r.Hits != 3 || len(r.Rows) != 2 {
		t.Fatalf("两条路径都该落库、合计 3 次：%+v", r)
	}
	for _, x := range r.Rows {
		if x.Path == "/.env" && !x.LastAt.Equal(t0.Add(2*time.Second)) {
			t.Fatalf("/.env 最近一次该是较晚的那次：%v", x.LastAt)
		}
	}
}
