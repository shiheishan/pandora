package handler

// 节点端二进制的磁盘落盘 gzip 分发：
// 优先直出构建期预生成的 <artifact>.gz；若无预生成文件（老构建包或测试夹具），在 singleflight 内流式压缩写入可写临时缓存目录
// （绝不往只读的 DistDir 写文件），每次下载打开独立的 *os.File 交给 http.ServeContent，不在 Go 堆内常驻 []byte 或整包 bytes.Buffer。

import (
	"cmp"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	pdndGzipCacheSubdir   = "pandora-pdnd-gzip"
	pdndGzipCacheMaxFiles = 4
)

// gzipFlight 让同一份产物在缓存文件尚未建好时同时只流式压缩一次，后到的等待落盘完成后各开自己的 *os.File。
var gzipFlight singleflight.Group

func defaultGzipCacheDir() string {
	return filepath.Join(os.TempDir(), pdndGzipCacheSubdir)
}

func acceptsGzip(h string) bool {
	for _, part := range strings.Split(h, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		return strings.TrimSpace(strings.ReplaceAll(params, " ", "")) != "q=0"
	}
	return false
}

func openNonEmptyFile(path string) (*os.File, error) {
	f, err := os.Open(path) //nolint:gosec // path 由内部受控缓存目录与 64 位摘要拼成
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || st.IsDir() || st.Size() == 0 {
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		return nil, os.ErrNotExist
	}
	return f, nil
}

// gzipArtifactFile 在可写缓存目录 cacheDir（空串取系统临时目录下的子目录）查找或原子流式生成 <sha>.gz，返回独立打开的 *os.File。
func gzipArtifactFile(cacheDir, sha string, src io.Reader) (*os.File, error) {
	if cacheDir == "" {
		cacheDir = defaultGzipCacheDir()
	}
	finalPath := filepath.Join(cacheDir, sha+".gz")
	if f, err := openNonEmptyFile(finalPath); err == nil {
		return f, nil
	}

	_, err, _ := gzipFlight.Do(finalPath, func() (any, error) {
		if f, err := openNonEmptyFile(finalPath); err == nil {
			_ = f.Close()
			return finalPath, nil
		}
		if err := os.MkdirAll(cacheDir, 0o700); err != nil {
			return nil, err
		}
		tmp, err := os.CreateTemp(cacheDir, sha+".*.tmp")
		if err != nil {
			return nil, err
		}
		tmpPath := tmp.Name()
		cleanup := true
		defer func() {
			if cleanup {
				_ = tmp.Close()
				_ = os.Remove(tmpPath)
			}
		}()

		zw, err := gzip.NewWriterLevel(tmp, gzip.BestCompression)
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(zw, src); err != nil {
			_ = zw.Close()
			return nil, err
		}
		if err := zw.Close(); err != nil {
			return nil, err
		}
		if err := tmp.Close(); err != nil {
			return nil, err
		}
		if err := os.Rename(tmpPath, finalPath); err != nil {
			return nil, err
		}
		cleanup = false
		pruneGzipCacheDir(cacheDir, pdndGzipCacheMaxFiles)
		return finalPath, nil
	})
	if err != nil {
		return nil, err
	}
	return openNonEmptyFile(finalPath)
}

func pruneGzipCacheDir(cacheDir string, keep int) {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	type item struct {
		path    string
		modTime time.Time
	}
	var gzFiles []item
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".gz") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		gzFiles = append(gzFiles, item{path: filepath.Join(cacheDir, e.Name()), modTime: info.ModTime()})
	}
	if len(gzFiles) <= keep {
		return
	}
	slices.SortFunc(gzFiles, func(a, b item) int {
		return cmp.Compare(b.modTime.UnixNano(), a.modTime.UnixNano())
	})
	for _, old := range gzFiles[keep:] {
		_ = os.Remove(old.path)
	}
}
