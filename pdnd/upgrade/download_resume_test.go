package upgrade

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// distServer 照面板的 /pdnd/bin 回包（panel 的 handler/pdnd_dist.go）：http.ServeContent（认 Range 与 If-Range），
// 原文的强 ETag 是内容摘要，带 Accept-Encoding: gzip 时回压缩表示、ETag 另算。
type distServer struct {
	*httptest.Server
	mu       sync.Mutex
	binary   []byte
	gz       []byte
	gzTag    string
	noETag   bool // 不回 ETag
	noGzip   bool // 只会回原文
	failNext int  // 接下来这么多次请求直接回 503
	seen     []distRequest
}

type distRequest struct {
	Range, IfRange, ETag string
	Status               int
	Sent                 int64
}

type countingWriter struct {
	http.ResponseWriter
	status int
	sent   int64
}

func (w *countingWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *countingWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(p)
	w.sent += int64(n)
	return n, err
}

func gzipBytes(t *testing.T, raw []byte, level int) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, level)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newDistServer(t *testing.T, binary []byte) *distServer {
	t.Helper()
	d := &distServer{}
	d.setBinary(t, binary)
	d.Server = httptest.NewTLSServer(http.HandlerFunc(d.serve))
	t.Cleanup(d.Close)
	return d
}

// setBinary 换掉服务器上的二进制（原文与压缩表示的 ETag 都跟着变）。
func (d *distServer) setBinary(t *testing.T, binary []byte) {
	t.Helper()
	gz := gzipBytes(t, binary, gzip.BestCompression)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.binary, d.gz, d.gzTag = binary, gz, "-gzip"
}

// recompress 模拟面板换了压缩实现：原文不变，压缩表示的字节与 ETag 变了。
func (d *distServer) recompress(t *testing.T) {
	t.Helper()
	gz := gzipBytes(t, d.binary, gzip.BestSpeed)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gz, d.gzTag = gz, "-gzip2"
}

func (d *distServer) serve(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	binary, gz, gzTag, noETag, noGzip := d.binary, d.gz, d.gzTag, d.noETag, d.noGzip
	fail := d.failNext > 0
	if fail {
		d.failNext--
	}
	d.mu.Unlock()

	cw := &countingWriter{ResponseWriter: w}
	rec := distRequest{Range: r.Header.Get("Range"), IfRange: r.Header.Get("If-Range")}
	defer func() {
		rec.Status, rec.Sent = cw.status, cw.sent
		d.mu.Lock()
		d.seen = append(d.seen, rec)
		d.mu.Unlock()
	}()
	if fail {
		http.Error(cw, "busy", http.StatusServiceUnavailable)
		return
	}
	sum := sha256.Sum256(binary)
	body, tag := binary, `"`+hex.EncodeToString(sum[:])+`"`
	if !noGzip && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		body, tag = gz, `"`+hex.EncodeToString(sum[:])+gzTag+`"`
		cw.Header().Set("Content-Encoding", "gzip")
	}
	cw.Header().Set("Content-Type", "application/octet-stream")
	if !noETag {
		cw.Header().Set("ETag", tag)
		rec.ETag = tag
	}
	http.ServeContent(cw, r, "pandora-native", time.Time{}, bytes.NewReader(body))
}

func (d *distServer) set(change func(*distServer)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	change(d)
}

func (d *distServer) requests() []distRequest {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]distRequest(nil), d.seen...)
}

// cutTransport 在节点端读到 after 字节后取消这次请求的 ctx：等于慢线路上撞到下载时限。
// 已经读到的字节照常交给调用方，所以 read 就是节点端这一次拿到手的字节数。
type cutTransport struct {
	base   http.RoundTripper
	after  int64
	cancel context.CancelFunc
	read   int64
}

func (c *cutTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := c.base.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	resp.Body = &cutBody{ReadCloser: resp.Body, c: c}
	return resp, nil
}

type cutBody struct {
	io.ReadCloser
	c *cutTransport
}

func (b *cutBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.c.read += int64(n)
	if b.c.read >= b.c.after {
		b.c.cancel()
	}
	return n, err
}

// stageInterrupted 跑一次会在读到 after 字节后被打断的 Stage，返回节点端这次读到的字节数和它的错误。
func stageInterrupted(t *testing.T, a *Agent, req StageRequest, after int64) (int64, error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	base := a.Transport
	cut := &cutTransport{base: base, after: after, cancel: cancel}
	a.Transport = cut
	defer func() { a.Transport = base }()
	err := a.Stage(ctx, req)
	if code, _ := ReasonOf(err, ""); code != ReasonDownloadFailed {
		t.Fatalf("被打断的下载应回 download_failed，实际 code=%q err=%v", code, err)
	}
	if cut.read < after {
		t.Fatalf("打断前只读到 %d 字节，不到 %d", cut.read, after)
	}
	return cut.read, err
}

// resumeTestBinary 造一份压得动又压不没的内容（一半随机一半零），压缩后仍有几百 KiB，够打断在半路。
func resumeTestBinary(seed uint64, size int) []byte {
	rng := rand.New(rand.NewPCG(seed, 7))
	out := make([]byte, size)
	for i := 0; i+64 <= size; i += 64 {
		for j := range 32 {
			out[i+j] = byte(rng.UintN(256))
		}
	}
	return out
}

func stagedBinary(t *testing.T, a *Agent) []byte {
	t.Helper()
	next, err := os.ReadFile(filepath.Join(a.Dir, FileNext))
	if err != nil {
		t.Fatalf("读暂存的二进制：%v", err)
	}
	return next
}

// 慢线路上一次下不完：下一次升级接着上次的位置下，不从零开始（12-19 生产：一台机器每次都卡满 5 分钟超时，
// 每次重试又从头下，永远升不上去）。两次合计只传一份，拼出来的文件与清单摘要一致。
func TestAgentStageResumesInterruptedDownload(t *testing.T) {
	pub, priv := agentTestKeys(t)
	binary := resumeTestBinary(1, 1<<20)
	manifest, sig, _ := agentTestManifest(t, priv, pub, 200, binary, true)
	srv := newDistServer(t, binary)
	a := newTestAgent(t, pub, srv.Server, nil)
	req := StageRequest{JobID: "job-1", Manifest: manifest, Signature: sig, BinaryURL: srv.URL + "/pdnd/bin/pandora-native?manifest=abc"}

	got, err := stageInterrupted(t, a, req, 64<<10)
	if _, detail := ReasonOf(err, ""); !strings.Contains(detail, fmt.Sprintf("%d", got)) {
		t.Errorf("失败详情应写明已下 %d 字节，实际：%s", got, detail)
	}
	if _, e := os.Stat(filepath.Join(a.Dir, FileRequest)); e == nil {
		t.Fatal("没下完不该写 request")
	}

	req.JobID = "job-2"
	if err := a.Stage(context.Background(), req); err != nil {
		t.Fatalf("第二次应接着下完：%v", err)
	}
	if !bytes.Equal(stagedBinary(t, a), binary) {
		t.Fatal("续传拼出的二进制与原文不一致")
	}
	reqs := srv.requests()
	if len(reqs) != 2 {
		t.Fatalf("应只有 2 次请求，实际 %d：%+v", len(reqs), reqs)
	}
	if want := fmt.Sprintf("bytes=%d-", got); reqs[1].Range != want {
		t.Fatalf("第二次应从上次的位置续传 Range=%q，实际 %q", want, reqs[1].Range)
	}
	if reqs[1].IfRange == "" || reqs[1].IfRange != reqs[0].ETag {
		t.Fatalf("续传应带上次的 ETag 作 If-Range：第一次 ETag=%q，第二次 If-Range=%q", reqs[0].ETag, reqs[1].IfRange)
	}
	total := int64(len(srv.gz))
	if reqs[1].Status != http.StatusPartialContent || reqs[1].Sent != total-got {
		t.Fatalf("第二次应只补剩下的 %d 字节（206），实际 HTTP %d、%d 字节", total-got, reqs[1].Status, reqs[1].Sent)
	}
	for _, name := range []string{FileNextTmp, FilePartial, FilePartialMeta} {
		if _, e := os.Stat(filepath.Join(a.Dir, name)); e == nil {
			t.Fatalf("暂存成功后不该留下 %s", name)
		}
	}
}

// 接不上的半截都要回到「从头下、照样能升」：不能卡住这台机器，更不能把拼错的文件交给助手。
func TestAgentStageResumeFallsBack(t *testing.T) {
	pub, priv := agentTestKeys(t)
	binary := resumeTestBinary(1, 1<<20)
	manifest, sig, _ := agentTestManifest(t, priv, pub, 200, binary, true)

	// interrupted 起一台服务器和一个已经下到一半的节点，返回节点手里的字节数。
	interrupted := func(t *testing.T, setup func(*distServer)) (*distServer, *Agent, StageRequest, int64) {
		t.Helper()
		srv := newDistServer(t, binary)
		if setup != nil {
			srv.set(setup)
		}
		a := newTestAgent(t, pub, srv.Server, nil)
		req := StageRequest{JobID: "job-1", Manifest: manifest, Signature: sig, BinaryURL: srv.URL + "/bin"}
		got, _ := stageInterrupted(t, a, req, 64<<10)
		return srv, a, req, got
	}
	stageOK := func(t *testing.T, a *Agent, req StageRequest, want []byte) {
		t.Helper()
		if err := a.Stage(context.Background(), req); err != nil {
			t.Fatalf("应下完并暂存成功：%v", err)
		}
		if !bytes.Equal(stagedBinary(t, a), want) {
			t.Fatal("暂存的二进制与原文不一致")
		}
	}
	noPartial := func(t *testing.T, a *Agent) {
		t.Helper()
		for _, name := range []string{FilePartial, FilePartialMeta, FileNextTmp, FileNext, FileRequest} {
			if _, e := os.Stat(filepath.Join(a.Dir, name)); e == nil {
				t.Fatalf("不该留下 %s", name)
			}
		}
	}

	t.Run("只会回原文的服务器也能续传", func(t *testing.T) {
		srv, a, req, got := interrupted(t, func(d *distServer) { d.noGzip = true })
		stageOK(t, a, req, binary)
		last := srv.requests()[1]
		if last.Status != http.StatusPartialContent || last.Sent != int64(len(binary))-got {
			t.Fatalf("应只补剩下的 %d 字节（206），实际 HTTP %d、%d 字节", int64(len(binary))-got, last.Status, last.Sent)
		}
	})

	t.Run("面板上的压缩表示换了：回整份，从头下", func(t *testing.T) {
		srv, a, req, _ := interrupted(t, nil)
		srv.recompress(t)
		stageOK(t, a, req, binary)
		last := srv.requests()[1]
		if last.Range == "" || last.Status != http.StatusOK || last.Sent != int64(len(srv.gz)) {
			t.Fatalf("If-Range 对不上应收到整份新表示（%d 字节）：%+v", len(srv.gz), last)
		}
	})

	t.Run("换了目标：丢掉半截，不带 Range", func(t *testing.T) {
		srv, a, req, _ := interrupted(t, nil)
		other := resumeTestBinary(2, 1<<20)
		req.Manifest, req.Signature, _ = agentTestManifest(t, priv, pub, 201, other, true)
		srv.setBinary(t, other)
		stageOK(t, a, req, other)
		if last := srv.requests()[1]; last.Range != "" || last.IfRange != "" {
			t.Fatalf("别的目标的半截不该拿来续传：%+v", last)
		}
	})

	t.Run("半截被改坏：这次摘要不符并清掉，下次从头下成功", func(t *testing.T) {
		srv, a, req, got := interrupted(t, func(d *distServer) { d.noGzip = true })
		part := filepath.Join(a.Dir, FilePartial)
		raw, err := os.ReadFile(part)
		if err != nil || int64(len(raw)) != got {
			t.Fatalf("半截应有 %d 字节：%d %v", got, len(raw), err)
		}
		raw[len(raw)/2] ^= 0xff
		if err := os.WriteFile(part, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		code, _ := ReasonOf(a.Stage(context.Background(), req), "")
		if code != ReasonSHA256Mismatch {
			t.Fatalf("拼出的文件摘要不符应回 sha256_mismatch，实际 %q", code)
		}
		noPartial(t, a)
		stageOK(t, a, req, binary)
		if last := srv.requests()[2]; last.Range != "" || last.Status != http.StatusOK {
			t.Fatalf("清掉之后应从头下：%+v", last)
		}
	})

	t.Run("面板一时回 503：半截留着，下次接着下", func(t *testing.T) {
		srv, a, req, got := interrupted(t, nil)
		srv.set(func(d *distServer) { d.failNext = 1 })
		err := a.Stage(context.Background(), req)
		code, detail := ReasonOf(err, "")
		if code != ReasonDownloadFailed || !strings.Contains(detail, fmt.Sprintf("%d", got)) {
			t.Fatalf("503 应回 download_failed 并写明已下 %d 字节：%q %s", got, code, detail)
		}
		stageOK(t, a, req, binary)
		if last := srv.requests()[2]; last.Range != fmt.Sprintf("bytes=%d-", got) || last.Status != http.StatusPartialContent {
			t.Fatalf("503 之后应从 %d 续传：%+v", got, last)
		}
	})

	t.Run("服务器不给 ETag：不留半截，下次从头下", func(t *testing.T) {
		srv, a, req, _ := interrupted(t, func(d *distServer) { d.noETag = true })
		noPartial(t, a)
		stageOK(t, a, req, binary)
		if last := srv.requests()[1]; last.Range != "" {
			t.Fatalf("没有校验值不该续传：%+v", last)
		}
	})
}

// 面板与下载源都不可信：压缩后很小、解压后超过上限的内容（摘要与清单相符也一样）不暂存，也不留下任何文件。
// 解压途中最多写到上限加 1 字节靠 unpack 里的 LimitReader，这条用例看不到途中的大小。
func TestAgentStageGzipBombStopsAtLimit(t *testing.T) {
	pub, priv := agentTestKeys(t)
	bomb := make([]byte, 1<<20) // 全零，压缩后约 1 KiB
	manifest, sig, _ := agentTestManifest(t, priv, pub, 200, bomb, true)
	srv := newDistServer(t, bomb)
	if len(srv.gz) > 8<<10 {
		t.Fatalf("夹具没压下去：%d 字节", len(srv.gz))
	}
	a := newTestAgent(t, pub, srv.Server, func(a *Agent) { a.MaxBytes = 64 << 10 })
	err := a.Stage(context.Background(), StageRequest{JobID: "job-1", Manifest: manifest, Signature: sig, BinaryURL: srv.URL + "/bin"})
	if code, _ := ReasonOf(err, ""); code != ReasonDownloadFailed {
		t.Fatalf("解压后超过上限应回 download_failed，实际 %q %v", code, err)
	}
	entries, err := os.ReadDir(a.Dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("暂存目录应是空的：%v %v", entries, err)
	}
}
