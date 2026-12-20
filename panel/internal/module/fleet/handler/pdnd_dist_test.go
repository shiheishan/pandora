package handler

// 节点端一键安装的公开路由：内容类型、缓存头、白名单与缺文件的 404 信封，
// 以及和订阅拉取的根路由 /:prefix/:token 挂在同一个引擎上不冲突。

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/aegispanel/aegis/internal/module/fleet/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
)

const pdndTestBinary = "amd64-bin\n"

func TestPinnedDownloadNeverFallsBackToLive(t *testing.T) {
	e := newPdndEngine(t, "https://panel.example.test")
	for _, query := range []string{"manifest=" + strings.Repeat("a", 64), "manifest=", "manifest=../", "manifest=x&manifest=y", "manifest=%ZZ"} {
		expectErr(t, doReq(e, http.MethodGet, "/pdnd/bin/"+service.PdndArtifactAMD64+"?"+query, ""), errs.NotFound, "")
	}
}

// newPdndEngine 挂上 /pdnd 路由与一条模拟的订阅拉取路由；分发目录里只有 amd64。
func newPdndEngine(t *testing.T, baseURL string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	e := gin.New()
	e.Use(httpx.RequestID(zap.NewNop()), httpx.Errors())
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, service.PdndArtifactAMD64), []byte(pdndTestBinary), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := service.New(nil, nil, nil)
	svc.UsePdndDist(dir, baseURL)
	New(svc).RegisterRoot(e)
	e.GET("/:prefix/:token", func(c *gin.Context) { c.String(http.StatusOK, "sub") })
	return e
}

func TestPdndInstallScriptRoute(t *testing.T) {
	w := doReq(newPdndEngine(t, "https://panel.example.com"), http.MethodGet, "/pdnd/install.sh", "")
	if w.Code != http.StatusOK {
		t.Fatalf("状态码 %d：%s", w.Code, w.Body)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/x-shellscript") {
		t.Fatalf("Content-Type %q", ct)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control %q", cc)
	}
	body := w.Body.String()
	if !strings.Contains(body, "https://panel.example.com") || strings.Contains(body, "@@PANEL_ORIGIN@@") {
		t.Fatal("脚本里的面板地址没有渲染")
	}
}

func TestPdndInstallScriptUnsafeOrigin(t *testing.T) {
	w := doReq(newPdndEngine(t, "http://panel.example.com"), http.MethodGet, "/pdnd/install.sh", "")
	expectErr(t, w, errs.Unavailable, "")
}

func TestPdndBinaryRoute(t *testing.T) {
	e := newPdndEngine(t, "https://panel.example.com")
	w := doReq(e, http.MethodGet, "/pdnd/bin/"+service.PdndArtifactAMD64, "")
	if w.Code != http.StatusOK || w.Body.String() != pdndTestBinary {
		t.Fatalf("状态码 %d body %q", w.Code, w.Body)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("Content-Type %q", ct)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("Cache-Control %q", cc)
	}
	if w.Header().Get("Last-Modified") == "" {
		t.Fatal("缺 Last-Modified（no-cache 靠它重验）")
	}

	// 白名单里但磁盘上没有：404 信封，不是 500
	expectErr(t, doReq(e, http.MethodGet, "/pdnd/bin/"+service.PdndArtifactARM64, ""), errs.NotFound, "")
	for _, name := range []string{"pandora-native-linux-386", "config.json"} {
		expectErr(t, doReq(e, http.MethodGet, "/pdnd/bin/"+name, ""), errs.NotFound, "")
	}
}

func TestPdndChecksumRoute(t *testing.T) {
	e := newPdndEngine(t, "https://panel.example.com")
	w := doReq(e, http.MethodGet, "/pdnd/sha256/"+service.PdndArtifactAMD64, "")
	want := fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(pdndTestBinary)), service.PdndArtifactAMD64)
	if w.Code != http.StatusOK || w.Body.String() != want {
		t.Fatalf("状态码 %d body %q，期望 %q", w.Code, w.Body, want)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control %q", cc)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("Content-Type %q", ct)
	}
	expectErr(t, doReq(e, http.MethodGet, "/pdnd/sha256/"+service.PdndArtifactARM64, ""), errs.NotFound, "")
	expectErr(t, doReq(e, http.MethodGet, "/pdnd/sha256/pandora-native-linux-386", ""), errs.NotFound, "")
}

// 和订阅拉取的 /:prefix/:token 共存：两段的其他路径照旧落到订阅。
func TestPdndRoutesCoexistWithSubscription(t *testing.T) {
	w := doReq(newPdndEngine(t, "https://panel.example.com"), http.MethodGet, "/abc/def", "")
	if w.Code != http.StatusOK || w.Body.String() != "sub" {
		t.Fatalf("状态码 %d body %q", w.Code, w.Body)
	}
}

// 带 Accept-Encoding: gzip 的节点端拿到压缩表示（Content-Encoding: gzip、独立 ETag），解压后与原文一致；
// 不带的（curl 一键安装）照旧收原文。
func TestPdndBinaryGzip(t *testing.T) {
	e := newPdndEngine(t, "")
	get := func(ae string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/pdnd/bin/"+service.PdndArtifactAMD64, nil)
		if ae != "" {
			req.Header.Set("Accept-Encoding", ae)
		}
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		return w
	}
	plain := get("")
	if plain.Header().Get("Content-Encoding") != "" || plain.Body.String() != pdndTestBinary {
		t.Fatalf("无 Accept-Encoding 应收原文：%q %q", plain.Header().Get("Content-Encoding"), plain.Body.String())
	}
	if get("gzip;q=0").Header().Get("Content-Encoding") != "" {
		t.Fatal("q=0 不应压缩")
	}
	z := get("br, gzip")
	if z.Header().Get("Content-Encoding") != "gzip" || z.Header().Get("ETag") == plain.Header().Get("ETag") {
		t.Fatalf("应收 gzip 表示且 ETag 独立：%v", z.Header())
	}
	r, err := gzip.NewReader(z.Body)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(r)
	if string(got) != pdndTestBinary {
		t.Fatalf("解压后不一致：%q", got)
	}
}

// 节点端的断点续传（pdnd/upgrade/download.go）靠这几条：ETag 是强校验值；压缩表示认 Range，If-Range 带它自己的 ETag 时
// 回 206、字节接得上；带别的校验值（另一种表示的，或换版前那一份的）时回整份 200，节点端据此从头下。
func TestPdndBinaryGzipRange(t *testing.T) {
	e := newPdndEngine(t, "")
	get := func(rng, ifRange string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/pdnd/bin/"+service.PdndArtifactAMD64, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		if rng != "" {
			req.Header.Set("Range", rng)
			req.Header.Set("If-Range", ifRange)
		}
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		return w
	}
	full := get("", "")
	etag, body := full.Header().Get("ETag"), full.Body.Bytes()
	if !strings.HasPrefix(etag, `"`) || len(body) < 4 {
		t.Fatalf("压缩表示应带强 ETag：%q，%d 字节", etag, len(body))
	}
	cut := len(body) / 2
	rng := fmt.Sprintf("bytes=%d-", cut)

	part := get(rng, etag)
	if part.Code != http.StatusPartialContent || part.Header().Get("Content-Encoding") != "gzip" ||
		part.Header().Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", cut, len(body)-1, len(body)) ||
		!bytes.Equal(part.Body.Bytes(), body[cut:]) {
		t.Fatalf("续传应回 206 与剩下的字节：%d %v", part.Code, part.Header())
	}

	plainTag := strings.TrimSuffix(etag, `-gzip"`) + `"`
	if stale := get(rng, plainTag); stale.Code != http.StatusOK || !bytes.Equal(stale.Body.Bytes(), body) {
		t.Fatalf("If-Range 对不上应回整份：%d，%d 字节", stale.Code, stale.Body.Len())
	}
}

// gateReader 第一次被读时报信，放行后才给内容；记下自己被读过没有。
type gateReader struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
	body    io.Reader
	read    atomic.Bool
}

func (g *gateReader) Read(p []byte) (int, error) {
	g.read.Store(true)
	g.once.Do(func() { close(g.started) })
	<-g.release
	return g.body.Read(p)
}

// 缓存还没建好时同一份产物并发来两次：只有先到的去读、去压，后到的等它的结果，不读自己的那份（下载路由不登录，不能被并发放大）。
func TestGzipArtifactCompressesOnceUnderConcurrency(t *testing.T) {
	const sha = "test-gzip-singleflight"
	t.Cleanup(func() { gzipCache.Delete(sha) })
	payload := bytes.Repeat([]byte("pdnd"), 4096)
	first := &gateReader{started: make(chan struct{}), release: make(chan struct{}), body: bytes.NewReader(payload)}
	second := &gateReader{started: make(chan struct{}), release: make(chan struct{}), body: bytes.NewReader(payload)}
	close(second.release)

	type result struct {
		z   []byte
		err error
	}
	run := func(r io.Reader) chan result {
		ch := make(chan result, 1)
		go func() {
			z, err := gzipArtifact(sha, r)
			ch <- result{z, err}
		}()
		return ch
	}
	a := run(first)
	<-first.started
	b := run(second)
	select {
	case <-b:
		t.Fatal("先到的还在压，后到的不该自己压完返回")
	case <-time.After(100 * time.Millisecond):
	}
	close(first.release)
	ra, rb := <-a, <-b
	if ra.err != nil || rb.err != nil {
		t.Fatalf("压缩出错：%v %v", ra.err, rb.err)
	}
	if second.read.Load() {
		t.Fatal("后到的不该读自己的那份")
	}
	zr, err := gzip.NewReader(bytes.NewReader(rb.z))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(zr)
	if err != nil || !bytes.Equal(got, payload) || !bytes.Equal(ra.z, rb.z) {
		t.Fatalf("两次应拿到同一份压缩结果，解压后与原文一致：%v", err)
	}
}
