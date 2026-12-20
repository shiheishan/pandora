package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// 心跳接收端：单独一个公开应用（私有应用收不到生产机发来的请求）。只认 /hb/<令牌>：
//   POST status=ok|alert&problems=<条数>  记下这一次（生产 healthcheck.sh 每轮发）；可选 maint=<变更种类>（变更标记没到期时）、
//        errs=<报错标签,…>（有新出现或变多的报错时）、upgrade=<单元名>,<版本>,<结局>（24 小时内的面板升级结果）、
//        digest=<12 位十六进制>（alert 时问题集合的摘要，不含原文），见 panel/deploy/healthcheck.sh。
//        别的字段一律不看、不存：还没升级的面板机另带的 freeze=（冻结 12-19 撤掉）与节点轮次的 gate、gate_server、gate_count、
//        gate_recheck、gate_only、round、progress（轮次 12-19 由面板的节点收敛替换）照收下，不因它们拒收
//   GET                                   回最后一次（监控应用每分钟读；从没收到过回 {"received_at":"0001-…"}）
// 令牌不对、别的路径一律 404，不回任何提示。同一个应用另收定时运行的打卡（/run/<另一把令牌>，见 runs.go）。

// 心跳里可选字段的形状：变更种类是短小写词（如 panel）
var (
	beatWord = regexp.MustCompile(`^[a-z-]{0,20}$`)
	// 报错标签：err-<12 位十六进制>，逗号分隔，至多 20 个（healthcheck.sh 只发这么多）
	beatErrs = regexp.MustCompile(`^(err-[0-9a-f]{12}(,err-[0-9a-f]{12}){0,19})?$`)
	// upgrade 是 24 小时内面板升级或回滚的结果：<单元名>,<版本>,<结局>（与 healthcheck.sh 同形）
	beatUpgrade = regexp.MustCompile(`^([A-Za-z0-9-]{1,60},[0-9A-Za-z._-]{1,40},[a-z-]{1,20})?$`)
	beatDigest  = regexp.MustCompile(`^([0-9a-f]{12})?$`)
)

type hbServer struct {
	token    string
	runToken string // 定时运行打卡的令牌；空的不收打卡
	path     string
	runPath  string
	now      func() time.Time
	mu       sync.Mutex // 守 last 与 runs
	last     beat
	runs     map[string]runBeat
}

func newHBServer(token, runToken, dir string) *hbServer {
	s := &hbServer{token: token, runToken: runToken, path: filepath.Join(dir, "heartbeat.json"), runPath: filepath.Join(dir, "runs.json"), now: time.Now}
	if b, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(b, &s.last)
	}
	s.loadRuns()
	return s
}

func (s *hbServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if got, ok := strings.CutPrefix(r.URL.Path, "/run/"); ok && s.runToken != "" && tokenOK(got, s.runToken) {
		s.serveRuns(w, r)
		return
	}
	// 带子路径的（节点轮次用过的 /watch、/nodes）比不上令牌，同样 404
	got, ok := strings.CutPrefix(r.URL.Path, "/hb/")
	if !ok || !tokenOK(got, s.token) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		b := s.last
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(b)
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		status := r.PostForm.Get("status")
		n, err := strconv.Atoi(r.PostForm.Get("problems"))
		maint, errs := r.PostForm.Get("maint"), r.PostForm.Get("errs")
		upgrade, digest := r.PostForm.Get("upgrade"), r.PostForm.Get("digest")
		if (status != "ok" && status != "alert") || err != nil || n < 0 || n > 10000 ||
			!beatWord.MatchString(maint) || !beatErrs.MatchString(errs) || !beatUpgrade.MatchString(upgrade) || !beatDigest.MatchString(digest) {
			http.Error(w, "bad heartbeat", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		s.last = beat{ReceivedAt: s.now().UTC(), Status: status, Problems: n, Maint: maint, Errs: errs, Upgrade: upgrade, Digest: digest}
		b, _ := json.Marshal(s.last)
		s.mu.Unlock()
		if err := os.WriteFile(s.path, b, 0o600); err != nil {
			log.Printf("心跳写盘失败：%v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func runHB() error {
	token := env("WATCH_HEARTBEAT_TOKEN")
	if len(token) < 32 {
		return errors.New("没有 WATCH_HEARTBEAT_TOKEN（至少 32 字节）")
	}
	runToken := env("WATCH_RUN_TOKEN")
	if runToken != "" && (len(runToken) < 32 || runToken == token) {
		return errors.New("WATCH_RUN_TOKEN 至少 32 字节，且不能和 WATCH_HEARTBEAT_TOKEN 是同一把")
	}
	dir := env("AMP_DEPLOYMENT_DATA_DIRECTORY")
	if dir == "" {
		dir = "data"
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	port := env("PORT")
	if port == "" {
		port = "8081"
	}
	srv := &http.Server{Addr: "0.0.0.0:" + port, Handler: newHBServer(token, runToken, dir), ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
	}()
	log.Printf("心跳接收端启动")
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}
