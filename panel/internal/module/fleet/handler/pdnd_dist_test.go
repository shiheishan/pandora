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
	"strconv"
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

// 缓存还没建好时同一份产物并发来两次：只有先到的去读、去压并落盘到可写缓存目录，后到的等落盘完成各开独立 *os.File，不读自己的那份。
func TestGzipArtifactCompressesOnceUnderConcurrency(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cacheDir := t.TempDir()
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
			f, err := gzipArtifactFile(cacheDir, sha, r)
			if err != nil {
				ch <- result{nil, err}
				return
			}
			defer f.Close()
			z, err := io.ReadAll(f)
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

// 预生成 .gz 的校验与只读 DistDir 保护：
// 1. DistDir 下存在解压后摘要与原二进制一致的 .gz 时直接采用；
// 2. 若 .gz 陈旧（解压后摘要不等于当前二进制摘要），拒绝陈旧 .gz 并回退到可写临时缓存目录重压正确版本，且绝不往 DistDir 写入。
func TestPdndBinaryPrecompressedAndStaleFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	raw := []byte("fresh-pandora-native-v2\n")
	if err := os.WriteFile(filepath.Join(dir, service.PdndArtifactAMD64), raw, 0o400); err != nil {
		t.Fatal(err)
	}

	writeGZ := func(content []byte) []byte {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
		_, _ = zw.Write(content)
		_ = zw.Close()
		return buf.Bytes()
	}

	// 先放一份匹配的预生成 .gz（BestSpeed 压缩字节与回退的 BestCompression 不同，可验证确实直接用了预生成 .gz）
	preGZ := writeGZ(raw)
	gzPath := filepath.Join(dir, service.PdndArtifactAMD64+".gz")
	if err := os.WriteFile(gzPath, preGZ, 0o400); err != nil {
		t.Fatal(err)
	}

	e := gin.New()
	var writerHasReaderFrom atomic.Bool
	e.Use(httpx.RequestID(zap.NewNop()), httpx.Errors(), func(c *gin.Context) {
		_, ok := c.Writer.(io.ReaderFrom)
		writerHasReaderFrom.Store(ok)
		c.Next()
	})
	svc := service.New(nil, nil, nil)
	svc.UsePdndDist(dir, "https://panel.example.com")
	New(svc).RegisterRoot(e)

	req := httptest.NewRequest(http.MethodGet, "/pdnd/bin/"+service.PdndArtifactAMD64, nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), preGZ) {
		t.Fatalf("应直接返回预生成 .gz 字节：code=%d", w.Code)
	}
	t.Logf("gin ResponseWriter implements io.ReaderFrom: %v", writerHasReaderFrom.Load())

	// 换成陈旧错配的 .gz，并把 DistDir 设为只读（0500）：应拒绝陈旧 .gz，回退到可写临时目录压出新鲜内容，且 DistDir 内文件不被改写
	staleGZ := writeGZ([]byte("stale-old-v1\n"))
	_ = os.Chmod(gzPath, 0o600)
	if err := os.WriteFile(gzPath, staleGZ, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	w2 := httptest.NewRecorder()
	e.ServeHTTP(w2, req)
	if w2.Code != http.StatusOK {
		t.Fatalf("陈旧 .gz 回退失败：code=%d", w2.Code)
	}
	zr, err := gzip.NewReader(w2.Body)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(zr)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("陈旧 .gz 不应被发给节点，期望解压得新内容，实际 %q (err=%v)", got, err)
	}
}

type blockingResponseWriter struct {
	gin.ResponseWriter
	entered chan<- struct{}
	release <-chan struct{}
	once    sync.Once
}

func (w *blockingResponseWriter) Write(b []byte) (int, error) {
	if w.Status() == http.StatusOK {
		w.once.Do(func() { close(w.entered) })
		<-w.release
	}
	return w.ResponseWriter.Write(b)
}

// /pdnd/bin 并发下载上限保护：前 8 路并发占满传输槽后，第 9 路起立即返回 503 Service Unavailable 且带 Retry-After: 5..15；
// 前序连接传输完毕释放槽位后，后续请求恢复 200 OK。
func TestPdndBinaryConcurrencyLimit503WithRetryAfter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, service.PdndArtifactAMD64), []byte(pdndTestBinary), 0o600); err != nil {
		t.Fatal(err)
	}

	release := make(chan struct{})
	var gatedCount atomic.Int32
	enteredChans := make([]chan struct{}, DefaultMaxPdndDownloads)
	for i := range enteredChans {
		enteredChans[i] = make(chan struct{})
	}

	e := gin.New()
	e.Use(httpx.RequestID(zap.NewNop()), httpx.Errors(), func(c *gin.Context) {
		if c.Request.Header.Get("X-Hold-Stream") == "1" {
			idx := int(gatedCount.Add(1)) - 1
			if idx >= 0 && idx < len(enteredChans) {
				c.Writer = &blockingResponseWriter{
					ResponseWriter: c.Writer,
					entered:        enteredChans[idx],
					release:        release,
				}
			}
		}
		c.Next()
	})

	svc := service.New(nil, nil, nil)
	svc.UsePdndDist(dir, "https://panel.example.com")
	New(svc).RegisterRoot(e)

	var wg sync.WaitGroup
	wg.Add(DefaultMaxPdndDownloads)
	codes := make([]int, DefaultMaxPdndDownloads)
	for i := 0; i < DefaultMaxPdndDownloads; i++ {
		go func(slot int) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/pdnd/bin/"+service.PdndArtifactAMD64, nil)
			req.Header.Set("Accept-Encoding", "gzip")
			req.Header.Set("X-Hold-Stream", "1")
			w := httptest.NewRecorder()
			e.ServeHTTP(w, req)
			codes[slot] = w.Code
		}(i)
	}
	for i := 0; i < DefaultMaxPdndDownloads; i++ {
		<-enteredChans[i]
	}

	// 第 9 路（及多次采样检查抖动范围）应立即收到 503 + Retry-After in [5, 15]
	for probe := 0; probe < 8; probe++ {
		req9 := httptest.NewRequest(http.MethodGet, "/pdnd/bin/"+service.PdndArtifactAMD64, nil)
		req9.Header.Set("Accept-Encoding", "gzip")
		w9 := httptest.NewRecorder()
		e.ServeHTTP(w9, req9)
		if w9.Code != http.StatusServiceUnavailable {
			close(release)
			wg.Wait()
			t.Fatalf("并发满 8 路后第 9 路状态码 = %d，期望 503：%s", w9.Code, w9.Body.String())
		}
		raRaw := w9.Header().Get("Retry-After")
		raSec, err := strconv.Atoi(raRaw)
		if err != nil || raSec < 5 || raSec > 15 {
			close(release)
			wg.Wait()
			t.Fatalf("Retry-After = %q（解析=%d err=%v），期望 5..15 秒整数", raRaw, raSec, err)
		}
	}

	// 放行在途 8 路，验证全部 200 完成且槽位归还后新请求恢复 200
	close(release)
	wg.Wait()
	for i, code := range codes {
		if code != http.StatusOK {
			t.Fatalf("在途第 %d 路状态码 = %d，期望 200", i, code)
		}
	}

	reqAfter := httptest.NewRequest(http.MethodGet, "/pdnd/bin/"+service.PdndArtifactAMD64, nil)
	reqAfter.Header.Set("Accept-Encoding", "gzip")
	wAfter := httptest.NewRecorder()
	e.ServeHTTP(wAfter, reqAfter)
	if wAfter.Code != http.StatusOK {
		t.Fatalf("槽位释放后下载状态码 = %d，期望 200", wAfter.Code)
	}
}
