package upgrade

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	downloadTimeout    = 5 * time.Minute
	downloadMaxRetries = 3
	maxRetryAfter      = 30 * time.Second
)

var errRedirectPolicy = errors.New("redirect policy violation")

// redactURL 只保留 scheme、host、path，去掉查询串等可能含令牌的部分。
func redactURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	return u.Scheme + "://" + u.Host + path
}

func schemeAllowed(scheme string, allowHTTP bool) bool {
	if scheme == "https" {
		return true
	}
	return allowHTTP && scheme == "http"
}

func isRetryableHTTPStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// parseRetryAfter 解析 HTTP Retry-After（秒数或 HTTP-date），上限封顶 maxRetryAfter（30s）；未给或格式不认返回 0。
func parseRetryAfter(raw string, now time.Time) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if secs, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if secs <= 0 {
			return 0
		}
		d := time.Duration(secs) * time.Second
		if d > maxRetryAfter {
			return maxRetryAfter
		}
		return d
	}
	if at, err := http.ParseTime(raw); err == nil {
		d := at.Sub(now)
		if d <= 0 {
			return 0
		}
		if d > maxRetryAfter {
			return maxRetryAfter
		}
		return d
	}
	return 0
}

// defaultDownloadBackoff 计算第 attempt 次重试（0..2）的退避等待：
// 给了 Retry-After（≤30s）时尊重该值并附加 0..15% 正抖动（封顶 30s）；否则按 2s / 5s / 12s ± 30% 随机抖动。
func defaultDownloadBackoff(attempt int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		jitter := time.Duration(float64(retryAfter) * (rand.Float64() * 0.15))
		d := retryAfter + jitter
		if d > maxRetryAfter {
			return maxRetryAfter
		}
		return d
	}
	bases := [...]time.Duration{2 * time.Second, 5 * time.Second, 12 * time.Second}
	idx := attempt
	if idx < 0 {
		idx = 0
	} else if idx >= len(bases) {
		idx = len(bases) - 1
	}
	factor := 0.7 + rand.Float64()*0.6
	return time.Duration(float64(bases[idx]) * factor)
}

func (a *Agent) effectiveDownloadTimeout() time.Duration {
	if a.downloadTimeout > 0 {
		return a.downloadTimeout
	}
	return downloadTimeout
}

func (a *Agent) nextRetryWait(attempt int, retryAfter time.Duration) time.Duration {
	if a.retryBackoff != nil {
		return a.retryBackoff(attempt, retryAfter)
	}
	return defaultDownloadBackoff(attempt, retryAfter)
}

func unwrapURLError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		return ue.Err
	}
	return err
}

// download 将 rawURL 指向的二进制下载到 dst，返回内容的 sha256 小写 hex。
// 对 429（尊重 Retry-After≤30s）、502/503/504 及连接传输中断最多执行 3 次带抖动退避重试；
// 404/403 等确定性状态码不重试；所有尝试加退避总耗时严格受 downloadTimeout（5 分钟）约束。
func (a *Agent) download(ctx context.Context, rawURL, dst string, max int64) (string, error) {
	if max <= 0 {
		max = MaxBinaryBytes
	}

	ctx, cancel := context.WithTimeout(ctx, a.effectiveDownloadTimeout())
	defer cancel()

	parsed, err := url.Parse(rawURL)
	if err != nil {
		// url.Parse 与 NewRequest 的错误里带完整地址（查询串可能有令牌），不往外带。
		return "", Errorf(ReasonDownloadFailed, "下载地址无效")
	}

	client := &http.Client{
		Transport: a.Transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.Join(errRedirectPolicy, errors.New("跳转次数超过上限"))
			}
			if !schemeAllowed(req.URL.Scheme, a.AllowHTTP) {
				return errors.Join(errRedirectPolicy, errors.New("不跟随到非 https 的跳转"))
			}
			return nil
		},
	}
	if client.Transport == nil {
		client.Transport = http.DefaultTransport
	}

	var lastErr error
	for attempt := 0; attempt <= downloadMaxRetries; attempt++ {
		sum, retryable, retryAfter, attemptErr := a.downloadOnce(ctx, client, rawURL, parsed, dst, max)
		if attemptErr == nil {
			return sum, nil
		}
		lastErr = attemptErr
		if !retryable || attempt == downloadMaxRetries || ctx.Err() != nil {
			return "", lastErr
		}
		wait := a.nextRetryWait(attempt, retryAfter)
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return "", Errorf(ReasonDownloadFailed, "下载失败：%s：%v", redactURL(parsed), ctx.Err())
			case <-timer.C:
			}
		}
	}
	return "", lastErr
}

func (a *Agent) downloadOnce(ctx context.Context, client *http.Client, rawURL string, parsed *url.URL, dst string, max int64) (sum string, retryable bool, retryAfter time.Duration, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", false, 0, Errorf(ReasonDownloadFailed, "构造下载请求失败：%s", redactURL(parsed))
	}

	resp, err := client.Do(req)
	if err != nil {
		inner := unwrapURLError(err)
		if errors.Is(err, errRedirectPolicy) || ctx.Err() != nil {
			return "", false, 0, Errorf(ReasonDownloadFailed, "下载失败：%s：%v", redactURL(parsed), inner)
		}
		return "", true, 0, Errorf(ReasonDownloadFailed, "下载失败：%s：%v", redactURL(parsed), inner)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if isRetryableHTTPStatus(resp.StatusCode) {
			var ra time.Duration
			if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
				ra = parseRetryAfter(resp.Header.Get("Retry-After"), a.now())
			}
			return "", true, ra, Errorf(ReasonDownloadFailed, "下载返回 HTTP %d", resp.StatusCode)
		}
		return "", false, 0, Errorf(ReasonDownloadFailed, "下载返回 HTTP %d", resp.StatusCode)
	}

	if resp.ContentLength > max {
		return "", false, 0, Errorf(ReasonDownloadFailed, "超过上限 %d 字节", max)
	}

	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) //nolint:gosec // dst 为内部暂存文件路径
	if err != nil {
		return "", false, 0, Errorf(ReasonDownloadFailed, "打开暂存文件失败：%v", err)
	}

	h := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, max+1))
	syncErr := f.Sync()
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		inner := unwrapURLError(copyErr)
		return "", ctx.Err() == nil, 0, Errorf(ReasonDownloadFailed, "下载失败：%s：%v", redactURL(parsed), inner)
	}
	if syncErr != nil {
		_ = os.Remove(dst)
		return "", false, 0, Errorf(ReasonDownloadFailed, "同步暂存文件失败：%v", syncErr)
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return "", false, 0, Errorf(ReasonDownloadFailed, "关闭暂存文件失败：%v", closeErr)
	}
	if written > max {
		_ = os.Remove(dst)
		return "", false, 0, Errorf(ReasonDownloadFailed, "超过上限 %d 字节", max)
	}

	return hex.EncodeToString(h.Sum(nil)), false, 0, nil
}
