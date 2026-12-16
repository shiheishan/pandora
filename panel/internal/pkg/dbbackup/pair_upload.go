package dbbackup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
)

// UploadPair 只替代双文件 hook。不能用于有签名清单、检查点和远端留存的 webdav-upload。
func UploadPair(ctx context.Context, archive, checksum string, log io.Writer) error {
	raw, err := readPrivateFile("/etc/pandora/backup-pair.json", 64<<10)
	if err != nil {
		return errors.New("backup pair: config unavailable")
	}
	var cfg struct {
		Endpoint  string `json:"endpoint"`
		BasePath  string `json:"base_path"`
		Username  string `json:"username"`
		Password  string `json:"password"`
		SplitFour bool   `json:"split_four"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&cfg) != nil || ensureJSONEOF(dec) != nil || strings.TrimSpace(cfg.BasePath) == "" || cfg.Username == "" || strings.Contains(cfg.Username, ":") || cfg.Password == "" {
		return errors.New("backup pair: invalid config")
	}
	target, err := ParseTarget(ctx, nil, cfg.Endpoint, cfg.BasePath, cfg.Username, cfg.Password, false)
	if err != nil {
		return errors.New("backup pair: invalid target")
	}
	c := NewWebDAVClient(target)
	defer c.http.CloseIdleConnections()
	return c.uploadPair(ctx, archive, checksum, log, 15*time.Second, cfg.SplitFour)
}

func (c *WebDAVClient) uploadPair(ctx context.Context, archive, checksum string, log io.Writer, backoff time.Duration, split bool) error {
	pair, err := VerifyLocalPair(archive, checksum)
	if err != nil {
		return errors.New("backup pair: local verification failed")
	}
	if !c.pairRequest(ctx, log, "mkdir", 1, "MKCOL", ArtifactRef{}, nil, "") {
		return errors.New("backup pair: mkdir failed")
	}
	put := func(ctx context.Context, log io.Writer, stage, path string, ref ArtifactRef, size, offset int64, suffix string) error {
		f, _, err := openSecureRegular(path, size, true)
		if err != nil {
			return errors.New("backup pair: local file unavailable")
		}
		defer f.Close()
		for attempt := 1; ; attempt++ {
			body := io.NewSectionReader(f, offset, ref.Bytes)
			if c.pairRequest(ctx, log, stage, attempt, http.MethodPut, ref, body, suffix) {
				return nil
			}
			if attempt == 3 {
				return fmt.Errorf("backup pair: %s failed", stage)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
		}
	}
	// 只在独立目录显式启用。按 part0 到 part3 拼接后，用原始 SHA256 校验整份密文。
	// 四片全部核过才上传校验文件，失败不能把残片当作一份可恢复的备份。
	checksumSuffix := ""
	if split {
		size := pair.Archive.Bytes
		if size < 4 {
			return errors.New("backup pair: archive too short")
		}
		group, partCtx := errgroup.WithContext(ctx)
		var mu sync.Mutex
		for i := range int64(4) {
			group.Go(func() error {
				var lines bytes.Buffer
				defer func() { mu.Lock(); defer mu.Unlock(); _, _ = lines.WriteTo(log) }()
				part := pair.Archive
				offset := size * i / 4
				part.Bytes = size*(i+1)/4 - offset
				stage := fmt.Sprintf("part%d", i)
				if err := put(partCtx, &lines, stage, archive, part, size, offset, "."+stage); err != nil {
					return err
				}
				if !c.pairRequest(partCtx, &lines, "verify-"+stage, 1, http.MethodHead, part, nil, "."+stage) {
					return errors.New("backup pair: part length verification failed")
				}
				return nil
			})
		}
		if err := group.Wait(); err != nil {
			return err
		}
		checksumSuffix = ".parts4.sha256"
	} else if err := put(ctx, log, "archive", archive, pair.Archive, pair.Archive.Bytes, 0, ""); err != nil {
		return err
	}
	if err := put(ctx, log, "checksum", checksum, pair.Checksum, pair.Checksum.Bytes, 0, checksumSuffix); err != nil {
		return err
	}
	if !split && !c.pairRequest(ctx, log, "verify", 1, http.MethodHead, pair.Archive, nil, "") {
		return errors.New("backup pair: remote length verification failed")
	}
	if !c.pairRequest(ctx, log, "verify-checksum", 1, http.MethodHead, pair.Checksum, nil, checksumSuffix) {
		return errors.New("backup pair: remote checksum length verification failed")
	}
	return nil
}

func (c *WebDAVClient) pairRequest(ctx context.Context, log io.Writer, stage string, attempt int, method string, ref ArtifactRef, body io.Reader, suffix string) bool {
	start := time.Now()
	// 回调可能晚于 Do 返回；未完成发送时不以首字节时间（可能是 100 Continue）代替。
	var written atomic.Int64
	var reused atomic.Bool
	trace := &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) { reused.Store(info.Reused) },
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				written.Store(time.Since(start).Nanoseconds())
			}
		},
	}
	req, err := c.request(httptrace.WithClientTrace(ctx, trace), method, ref.Name, body)
	if err != nil {
		return false
	}
	if suffix != "" {
		req.URL.Path = strings.TrimSuffix(req.URL.Path, ".sha256") + suffix
	}
	if body != nil {
		req.ContentLength = ref.Bytes
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	resp, err := c.http.Do(req)
	status := 0
	if err == nil {
		defer resp.Body.Close()
		status = resp.StatusCode
		_, err = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	}
	sent := time.Duration(written.Load())
	total := time.Since(start)
	sendMS, waitMS := int64(-1), int64(-1)
	if sent > 0 {
		sendMS, waitMS = sent.Milliseconds(), (total - sent).Milliseconds()
	}
	fmt.Fprintf(log, "backup pair: stage=%s attempt=%d status=%d reused=%t send_ms=%d wait_ms=%d total_ms=%d\n", stage, attempt, status, reused.Load(), sendMS, waitMS, total.Milliseconds())
	if err != nil {
		return false
	}
	if method == "MKCOL" && status == http.StatusMethodNotAllowed {
		return true
	}
	if status != http.StatusOK && status != http.StatusCreated && status != http.StatusNoContent {
		return false
	}
	if method == http.MethodHead {
		return status == http.StatusOK && resp.ContentLength == ref.Bytes
	}
	return body == nil || sent > 0
}
