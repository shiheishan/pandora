package upgrade

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestAgentDownloadRetries429And502ThenSucceeds(t *testing.T) {
	pub, priv := agentTestKeys(t)
	binary := []byte("pandora-binary-retry-ok-v2")
	manifest, sig, _ := agentTestManifest(t, priv, pub, 200, binary, true)

	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		switch n {
		case 1:
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
		case 2:
			w.WriteHeader(http.StatusBadGateway)
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(binary)
		}
	}))
	t.Cleanup(srv.Close)

	var recordedRetryAfter []time.Duration
	a := newTestAgent(t, pub, srv, func(a *Agent) {
		a.retryBackoff = func(_ int, retryAfter time.Duration) time.Duration {
			recordedRetryAfter = append(recordedRetryAfter, retryAfter)
			return 5 * time.Millisecond
		}
	})

	err := a.Stage(context.Background(), StageRequest{
		JobID:            "550e8400-e29b-41d4-a716-446655440001",
		Manifest:         manifest,
		Signature:        sig,
		BinaryURL:        srv.URL + "/pdnd/bin/pandora-native-local",
		ConfirmWithinSec: 180,
	})
	if err != nil {
		t.Fatalf("前两次 429/502、第三次 200 应下载成功: %v", err)
	}
	if hits.Load() != 3 {
		t.Fatalf("应请求 3 次，实际 %d", hits.Load())
	}
	if len(recordedRetryAfter) != 2 || recordedRetryAfter[0] != time.Second || recordedRetryAfter[1] != 0 {
		t.Fatalf("429 应解析出 Retry-After=1s，502 为 0，实际 %v", recordedRetryAfter)
	}
	got, err := os.ReadFile(filepath.Join(a.Dir, FileNext))
	if err != nil || !bytesEqual(got, binary) {
		t.Fatalf("暂存文件内容不符: %v", err)
	}
}

func TestAgentDownloadRetriesMidStreamDisconnect(t *testing.T) {
	pub, priv := agentTestKeys(t)
	binary := []byte("pandora-binary-after-conn-drop-payload")
	manifest, sig, _ := agentTestManifest(t, priv, pub, 200, binary, true)

	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Content-Length", "99999")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("partial"))
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
				}
			}
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(binary)
	}))
	t.Cleanup(srv.Close)

	a := newTestAgent(t, pub, srv, func(a *Agent) {
		a.retryBackoff = func(int, time.Duration) time.Duration { return 5 * time.Millisecond }
	})

	if err := a.Stage(context.Background(), StageRequest{
		JobID:            "550e8400-e29b-41d4-a716-446655440002",
		Manifest:         manifest,
		Signature:        sig,
		BinaryURL:        srv.URL + "/pdnd/bin/pandora-native-local",
		ConfirmWithinSec: 180,
	}); err != nil {
		t.Fatalf("连接中断后重试应成功: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("应请求 2 次，实际 %d", hits.Load())
	}
}

func TestAgentDownloadDoesNotRetry404Or403AndExhaustsAfter4Attempts(t *testing.T) {
	pub, priv := agentTestKeys(t)
	binary := []byte("pandora-binary")
	manifest, sig, _ := agentTestManifest(t, priv, pub, 200, binary, true)

	for _, httpCode := range []int{http.StatusNotFound, http.StatusForbidden} {
		var hits atomic.Int32
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.WriteHeader(httpCode)
		}))
		a := newTestAgent(t, pub, srv, func(a *Agent) {
			a.retryBackoff = func(int, time.Duration) time.Duration { return time.Millisecond }
		})
		err := a.Stage(context.Background(), StageRequest{
			JobID:            "550e8400-e29b-41d4-a716-446655440003",
			Manifest:         manifest,
			Signature:        sig,
			BinaryURL:        srv.URL + "/pdnd/bin/pandora-native-local",
			ConfirmWithinSec: 180,
		})
		srv.Close()
		if reason, _ := ReasonOf(err, ""); reason != ReasonDownloadFailed {
			t.Fatalf("HTTP %d 应返回 download_failed，得 %s (%v)", httpCode, reason, err)
		}
		if hits.Load() != 1 {
			t.Fatalf("HTTP %d 确定性错误不应重试，实际请求 %d 次", httpCode, hits.Load())
		}
	}

	// 连续 4 次 429（首次 + 3 次重试）后停止并返回 download_failed
	var hits429 atomic.Int32
	srv429 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits429.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv429.Close()
	a429 := newTestAgent(t, pub, srv429, func(a *Agent) {
		a.retryBackoff = func(int, time.Duration) time.Duration { return time.Millisecond }
	})
	err := a429.Stage(context.Background(), StageRequest{
		JobID:            "550e8400-e29b-41d4-a716-446655440004",
		Manifest:         manifest,
		Signature:        sig,
		BinaryURL:        srv429.URL + "/pdnd/bin/pandora-native-local",
		ConfirmWithinSec: 180,
	})
	if code, _ := ReasonOf(err, ""); code != ReasonDownloadFailed || hits429.Load() != 4 {
		t.Fatalf("连续 429 应最多尝试 4 次（含 3 次重试）后返回 download_failed：hits=%d code=%s err=%v", hits429.Load(), code, err)
	}
}

func TestAgentDownloadTotalElapsedBoundedByDownloadTimeout(t *testing.T) {
	pub, priv := agentTestKeys(t)
	binary := []byte("pandora-binary")
	manifest, sig, _ := agentTestManifest(t, priv, pub, 200, binary, true)

	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	// 将总下载超时设为 80ms，即使单次退避要睡 30s，也必须在总超时到期时立刻中止返回 download_failed
	a := newTestAgent(t, pub, srv, func(a *Agent) {
		a.downloadTimeout = 80 * time.Millisecond
		a.retryBackoff = func(int, time.Duration) time.Duration { return 10 * time.Second }
	})

	start := time.Now()
	err := a.Stage(context.Background(), StageRequest{
		JobID:            "550e8400-e29b-41d4-a716-446655440005",
		Manifest:         manifest,
		Signature:        sig,
		BinaryURL:        srv.URL + "/pdnd/bin/pandora-native-local",
		ConfirmWithinSec: 180,
	})
	elapsed := time.Since(start)
	if code, _ := ReasonOf(err, ""); code != ReasonDownloadFailed {
		t.Fatalf("总超时到期应返回 download_failed，得 %s (%v)", code, err)
	}
	if elapsed > 1500*time.Millisecond || hits.Load() != 1 {
		t.Fatalf("退避等待应受总 downloadTimeout 约束立即退出：elapsed=%v hits=%d", elapsed, hits.Load())
	}

	// Retry-After 解析与 30s 封顶核对
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	if got := parseRetryAfter("120", now); got != 30*time.Second {
		t.Fatalf("Retry-After=120 应封顶 30s，得 %v", got)
	}
	if got := parseRetryAfter("5", now); got != 5*time.Second {
		t.Fatalf("Retry-After=5 应为 5s，得 %v", got)
	}
	if d := defaultDownloadBackoff(0, 30*time.Second); d != 30*time.Second {
		t.Fatalf("defaultDownloadBackoff 封顶不应超过 30s，得 %v", d)
	}
}
