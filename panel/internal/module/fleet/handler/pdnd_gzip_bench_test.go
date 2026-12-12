package handler

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/aegispanel/aegis/internal/module/fleet/service"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
)

func readProcRSSKB() (rssKB, hwmKB uint64) {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "VmRSS:") {
			if fields := strings.Fields(line); len(fields) >= 2 {
				rssKB, _ = strconv.ParseUint(fields[1], 10, 64)
			}
		} else if strings.HasPrefix(line, "VmHWM:") {
			if fields := strings.Fields(line); len(fields) >= 2 {
				hwmKB, _ = strconv.ParseUint(fields[1], 10, 64)
			}
		}
	}
	return rssKB, hwmKB
}

func make40MBBinaryLike() []byte {
	const size = 40 * 1024 * 1024
	buf := make([]byte, size)
	rng := rand.New(rand.NewPCG(42, 20261212))
	pat := []byte{0x48, 0x89, 0xe5, 0x48, 0x83, 0xec, 0x20, 0x48, 0x8b, 0x45, 0xf8, 0x48, 0x85, 0xc0, 0x74, 0x0a}
	for off := 0; off < size; off += 24 {
		n := copy(buf[off:], pat)
		if off+n+8 <= size {
			binary.LittleEndian.PutUint64(buf[off+n:], rng.Uint64())
		}
	}
	return buf
}

func prepare40MBDistDir(t *testing.T, precompressed bool) string {
	t.Helper()
	dir := t.TempDir()
	artPath := filepath.Join(dir, service.PdndArtifactAMD64)
	payload := make40MBBinaryLike()
	if err := os.WriteFile(artPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if precompressed {
		gzFile, err := os.Create(artPath + ".gz")
		if err != nil {
			t.Fatal(err)
		}
		zw, _ := gzip.NewWriterLevel(gzFile, gzip.BestCompression)
		if _, err := zw.Write(payload); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := gzFile.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestPdndBinary50ConcurrentGzip40MBHeap 对 40 MiB 模拟节点二进制（含构建期预生成 .gz 与运行期临时目录回退两种路径）
// 发起 50 路并发 gzip 下载，采样 Go 堆与 RSS 峰值，并记录真 TCP 连接下 gin ResponseWriter 是否实现 io.ReaderFrom。
func TestPdndBinary50ConcurrentGzip40MBHeap(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode skips 40MB x 50 concurrent download benchmark")
	}

	for _, tc := range []struct {
		name          string
		precompressed bool
	}{
		{name: "runtime_disk_fallback", precompressed: false},
		{name: "precompressed_dist_gz", precompressed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			dir := prepare40MBDistDir(t, tc.precompressed)

			var readerFromTCP atomic.Bool
			e := gin.New()
			e.Use(httpx.RequestID(zap.NewNop()), httpx.Errors(), func(c *gin.Context) {
				_, ok := c.Writer.(io.ReaderFrom)
				readerFromTCP.Store(ok)
				c.Next()
			})
			svc := service.New(nil, nil, nil)
			svc.UsePdndDist(dir, "https://panel.example.test")
			// 堆内存基准专门观测 50 路同时在飞流式写出时的 Go 堆增量，此处把并发槽放开到 50（默认 8 槽超限回 503 由单测另行覆盖）
			New(svc).WithMaxPdndDownloads(50).RegisterRoot(e)

			// 预热摘要元数据（仅 64 位 hex，不缓存文件内容），测纯并发下载过程
			if tc.precompressed {
				f, err := svc.OpenPdndGzipArtifact(t.Context(), service.PdndArtifactAMD64, func() string {
					a, _ := svc.OpenPdndArtifact(t.Context(), service.PdndArtifactAMD64)
					defer a.File.Close()
					return a.SHA256
				}())
				if err != nil {
					t.Fatal(err)
				}
				_ = f.Close()
			} else {
				a, err := svc.OpenPdndArtifact(t.Context(), service.PdndArtifactAMD64)
				if err != nil {
					t.Fatal(err)
				}
				_ = os.Remove(filepath.Join(defaultGzipCacheDir(), a.SHA256+".gz"))
				_ = a.File.Close()
			}

			srv := httptest.NewServer(e)
			defer srv.Close()

			runtime.GC()
			runtime.GC()
			time.Sleep(20 * time.Millisecond)

			var baseMem runtime.MemStats
			runtime.ReadMemStats(&baseMem)
			baseRSS, baseHWM := readProcRSSKB()

			var peakHeapAlloc uint64
			var peakRSS uint64
			stopSample := make(chan struct{})
			var sampleWG sync.WaitGroup
			sampleWG.Add(1)
			go func() {
				defer sampleWG.Done()
				var ms runtime.MemStats
				for {
					select {
					case <-stopSample:
						return
					default:
					}
					runtime.ReadMemStats(&ms)
					for {
						old := atomic.LoadUint64(&peakHeapAlloc)
						if ms.HeapAlloc <= old || atomic.CompareAndSwapUint64(&peakHeapAlloc, old, ms.HeapAlloc) {
							break
						}
					}
					rss, _ := readProcRSSKB()
					for {
						old := atomic.LoadUint64(&peakRSS)
						if rss <= old || atomic.CompareAndSwapUint64(&peakRSS, old, rss) {
							break
						}
					}
					time.Sleep(5 * time.Millisecond)
				}
			}()

			tr := &http.Transport{
				MaxIdleConnsPerHost: 64,
				DisableCompression:  true,
			}
			defer tr.CloseIdleConnections()
			client := &http.Client{Transport: tr}

			const concurrency = 50
			var wg sync.WaitGroup
			startGate := make(chan struct{})
			errsCh := make(chan error, concurrency)
			var downloadedBytes atomic.Int64

			for i := 0; i < concurrency; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-startGate
					req, err := http.NewRequest(http.MethodGet, srv.URL+"/pdnd/bin/"+service.PdndArtifactAMD64, nil)
					if err != nil {
						errsCh <- err
						return
					}
					req.Header.Set("Accept-Encoding", "gzip")
					resp, err := client.Do(req)
					if err != nil {
						errsCh <- err
						return
					}
					defer resp.Body.Close()
					if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Encoding") != "gzip" {
						errsCh <- fmt.Errorf("status=%d ce=%q", resp.StatusCode, resp.Header.Get("Content-Encoding"))
						return
					}
					buf := make([]byte, 32*1024)
					n, err := io.CopyBuffer(io.Discard, resp.Body, buf)
					if err != nil {
						errsCh <- err
						return
					}
					downloadedBytes.Add(n)
				}()
			}

			close(startGate)
			wg.Wait()
			close(stopSample)
			sampleWG.Wait()
			close(errsCh)
			for err := range errsCh {
				t.Fatalf("请求失败: %v", err)
			}

			var afterMem runtime.MemStats
			runtime.ReadMemStats(&afterMem)
			runtime.GC()
			runtime.GC()
			var postGCMem runtime.MemStats
			runtime.ReadMemStats(&postGCMem)
			postRSS, postHWM := readProcRSSKB()

			deltaPeak := float64(0)
			if peakHeapAlloc > baseMem.HeapAlloc {
				deltaPeak = float64(peakHeapAlloc-baseMem.HeapAlloc) / (1024 * 1024)
			}
			retainedDelta := float64(int64(postGCMem.HeapAlloc)-int64(baseMem.HeapAlloc)) / (1024 * 1024)

			t.Logf("BENCH_AFTER[%s] readerFrom=%v baseHeapAlloc=%.2fMiB peakHeapAlloc=%.2fMiB deltaPeakHeapAlloc=%.2fMiB postGCHeapAlloc=%.2fMiB retainedHeapDelta=%.2fMiB totalAllocDelta=%.2fMiB baseRSS=%.2fMiB peakRSS=%.2fMiB postRSS=%.2fMiB baseHWM=%.2fMiB postHWM=%.2fMiB compressedPerResp=%.2fMiB",
				tc.name,
				readerFromTCP.Load(),
				float64(baseMem.HeapAlloc)/(1024*1024),
				float64(peakHeapAlloc)/(1024*1024),
				deltaPeak,
				float64(postGCMem.HeapAlloc)/(1024*1024),
				retainedDelta,
				float64(afterMem.TotalAlloc-baseMem.TotalAlloc)/(1024*1024),
				float64(baseRSS)/1024.0,
				float64(peakRSS)/1024.0,
				float64(postRSS)/1024.0,
				float64(baseHWM)/1024.0,
				float64(postHWM)/1024.0,
				float64(downloadedBytes.Load())/float64(concurrency)/(1024*1024),
			)

			// 预生成 .gz 路径下无运行期 gzip.Writer 字典开销，50 路并发堆增量远低于 8 MiB，且结束后零常驻压缩字节
			if tc.precompressed && deltaPeak >= 8.0 {
				t.Fatalf("预生成 .gz 50 路并发下载期间 Go 堆峰值增量 %.2f MiB >= 8 MiB", deltaPeak)
			}
			if retainedDelta >= 4.0 {
				t.Fatalf("下载结束 GC 后不应在堆内驻留压缩产物：retainedHeapDelta=%.2f MiB", retainedDelta)
			}
		})
	}
}
