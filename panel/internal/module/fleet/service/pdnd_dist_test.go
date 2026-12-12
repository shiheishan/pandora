package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

func TestPdndArtifactAllowed(t *testing.T) {
	if !PdndArtifactAllowed(PdndArtifactAMD64) || !PdndArtifactAllowed(PdndArtifactARM64) {
		t.Fatal("合法产物名应通过白名单")
	}
	bad := []string{
		"",
		"pandora-native-linux-386",
		"../pandora-native-linux-amd64",
		"pandora-native-linux-amd64/",
		"PANDORA-NATIVE-LINUX-AMD64",
		"pandora-native-linux-amd64.sha256",
	}
	for _, name := range bad {
		if PdndArtifactAllowed(name) {
			t.Fatalf("%q 不应在白名单内", name)
		}
	}
}

func TestOpenPdndArtifact(t *testing.T) {
	dir := t.TempDir()
	amd64Path := dir + "/" + PdndArtifactAMD64
	if err := os.WriteFile(amd64Path, []byte("amd64-bin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir+"/"+PdndArtifactARM64, 0o700); err != nil {
		t.Fatal(err)
	}

	s := New(nil, nil, nil)
	s.UsePdndDist(dir, "https://panel.example.com")

	a, err := s.OpenPdndArtifact(context.Background(), PdndArtifactAMD64)
	if err != nil {
		t.Fatalf("amd64: %v", err)
	}
	if a.Size != int64(len("amd64-bin\n")) {
		t.Fatalf("Size: got %d", a.Size)
	}
	b, err := io.ReadAll(a.File)
	_ = a.File.Close()
	if err != nil || string(b) != "amd64-bin\n" {
		t.Fatalf("内容: %v %q", err, b)
	}

	_, err = s.OpenPdndArtifact(context.Background(), PdndArtifactARM64)
	if errs.As(err).Code != errs.NotFound {
		t.Fatalf("arm64 目录: code=%v", errs.As(err).Code)
	}

	_, err = s.OpenPdndArtifact(context.Background(), "pandora-native-linux-386")
	if errs.As(err).Code != errs.NotFound {
		t.Fatalf("非白名单: code=%v", errs.As(err).Code)
	}
	if strings.Contains(errs.As(err).Message, dir) {
		t.Fatal("非白名单错误消息不应包含目录路径")
	}

	dirOnly := t.TempDir()
	s2 := New(nil, nil, nil)
	s2.UsePdndDist(dirOnly, "https://panel.example.com")
	_, errMissing := s2.OpenPdndArtifact(context.Background(), PdndArtifactAMD64)
	if errs.As(errMissing).Code != errs.NotFound {
		t.Fatalf("缺文件: %v", errMissing)
	}
	if strings.Contains(errs.As(errMissing).Message, dirOnly) {
		t.Fatal("缺文件时错误消息不应包含目录路径")
	}
}

func TestPdndChecksum(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/"+PdndArtifactAMD64, []byte("amd64-bin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(nil, nil, nil)
	s.UsePdndDist(dir, "https://panel.example.com")

	want := fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("amd64-bin\n")), PdndArtifactAMD64)
	got, err := s.PdndChecksum(context.Background(), PdndArtifactAMD64)
	if err != nil || got != want {
		t.Fatalf("checksum: err=%v got=%q want=%q", err, got, want)
	}

	_, err = s.PdndChecksum(context.Background(), PdndArtifactARM64)
	if errs.As(err).Code != errs.NotFound {
		t.Fatalf("缺文件: %v", err)
	}
}

func TestPdndOrigin(t *testing.T) {
	reject := []string{
		"",
		"http://panel.example.com",
		"ftp://panel.example.com",
		"https://",
		"https://user@panel.example.com",
		"https://panel.example.com?x=1",
		"https://panel.example.com/#f",
		"https://panel.example.com/$(id)",
		"https://panel.example.com/`id`",
		"https://panel.example.com/\"x",
		"https://panel.example.com/a b",
	}
	for _, raw := range reject {
		_, err := pdndOrigin(raw)
		if err == nil {
			t.Fatalf("应拒绝 %q", raw)
		}
	}

	cases := []struct {
		in, want string
	}{
		{"https://panel.example.com/", "https://panel.example.com"},
		{" https://panel.example.com:8443/base/ ", "https://panel.example.com:8443/base"},
		{"http://127.0.0.1:9000", "http://127.0.0.1:9000"},
		{"http://localhost:9000", "http://localhost:9000"},
		{"http://[::1]:9000", "http://[::1]:9000"},
	}
	for _, tc := range cases {
		got, err := pdndOrigin(tc.in)
		if err != nil {
			t.Fatalf("%q: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("%q: got %q want %q", tc.in, got, tc.want)
		}
	}
}

func TestPdndDistNotWired(t *testing.T) {
	s := New(nil, nil, nil)

	_, err := s.OpenPdndArtifact(context.Background(), PdndArtifactAMD64)
	if errs.As(err).Code != errs.NotFound {
		t.Fatalf("Open: %v", err)
	}

	_, err = s.PdndInstallScript(context.Background())
	if errs.As(err).Code != errs.Unavailable {
		t.Fatalf("InstallScript: %v", err)
	}
}

func TestPdndInstallScriptRendersOrigin(t *testing.T) {
	dir := t.TempDir()
	s := New(nil, nil, nil)
	s.UsePdndDist(dir, "https://panel.example.com/")

	script, err := s.PdndInstallScript(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(script, "#!/usr/bin/env bash") {
		t.Fatal("应以 shebang 开头")
	}
	if !strings.Contains(script, `PANEL_ORIGIN_DEFAULT="https://panel.example.com"`) {
		t.Fatal("应渲染默认面板地址")
	}
	if strings.Contains(script, pdndOriginPlaceholder) {
		t.Fatal("不应残留占位符")
	}

	s2 := New(nil, nil, nil)
	s2.UsePdndDist(dir, "http://panel.example.com")
	_, err = s2.PdndInstallScript(context.Background())
	if errs.As(err).Code != errs.Unavailable {
		t.Fatalf("非本机 http 应不可用: %v", err)
	}
}

func TestPdndDigestCachedUntilFileChanges(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, PdndArtifactAMD64)
	if err := os.WriteFile(path, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Service{}
	s.UsePdndDist(dir, "https://panel.example.com")
	ctx := context.Background()
	a1, err := s.OpenPdndArtifact(ctx, PdndArtifactAMD64)
	if err != nil {
		t.Fatal(err)
	}
	// 摘要算完后读位置要倒回开头，handler 才能整份发出去
	body, _ := io.ReadAll(a1.File)
	_ = a1.File.Close()
	if string(body) != "v1" {
		t.Fatalf("读位置没倒回开头：%q", body)
	}
	if err := os.WriteFile(path, []byte("v2-longer"), 0o644); err != nil {
		t.Fatal(err)
	}
	a2, err := s.OpenPdndArtifact(ctx, PdndArtifactAMD64)
	if err != nil {
		t.Fatal(err)
	}
	_ = a2.File.Close()
	if a1.SHA256 == a2.SHA256 {
		t.Fatal("文件换了摘要没变")
	}
}

// 设了通信域名后，脚本的默认下载源跟它走，不再是官网域名。
func TestPdndInstallScriptUsesCommDomain(t *testing.T) {
	s := New(nil, nil, nil)
	s.UsePdndDist(t.TempDir(), "https://panel.example.com")
	s.UseServers(fakeServers{base: "https://node.example.com"})
	script, err := s.PdndInstallScript(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(script, `PANEL_ORIGIN_DEFAULT="https://node.example.com"`) {
		t.Fatal("默认下载源应是通信域名")
	}
}

// 冷启动 50 路并发首请求同一预压缩 .gz：singleflight 保证只解压校验 1 次，且 50 路拿到的 *os.File 读位置均在开头、完整可读。
func TestOpenPdndGzipArtifact50ConcurrentColdStartSingleflight(t *testing.T) {
	dir := t.TempDir()
	raw := bytes.Repeat([]byte("pandora-native-cold-start-singleflight\n"), 32768) // ~1.25 MiB
	sumBytes := sha256.Sum256(raw)
	expectedSHA := hex.EncodeToString(sumBytes[:])

	if err := os.WriteFile(filepath.Join(dir, PdndArtifactAMD64), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	var gzBuf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&gzBuf, gzip.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	gzBytes := gzBuf.Bytes()
	if err := os.WriteFile(filepath.Join(dir, PdndArtifactAMD64+".gz"), gzBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	s := New(nil, nil, nil)
	s.UsePdndDist(dir, "https://panel.example.com")

	const workers = 50
	ready := make(chan struct{}, workers)
	start := make(chan struct{})
	errsCh := make(chan error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			ready <- struct{}{}
			<-start
			f, err := s.OpenPdndGzipArtifact(context.Background(), PdndArtifactAMD64, expectedSHA)
			if err != nil {
				errsCh <- fmt.Errorf("worker %d open: %w", idx, err)
				return
			}
			defer f.Close()
			gotGZ, err := io.ReadAll(f)
			if err != nil {
				errsCh <- fmt.Errorf("worker %d read: %w", idx, err)
				return
			}
			if !bytes.Equal(gotGZ, gzBytes) {
				errsCh <- fmt.Errorf("worker %d bytes len=%d want=%d (seek offset corrupted?)", idx, len(gotGZ), len(gzBytes))
			}
		}(i)
	}
	for i := 0; i < workers; i++ {
		<-ready
	}
	close(start)
	wg.Wait()
	close(errsCh)
	for err := range errsCh {
		t.Fatal(err)
	}

	if runs := s.pdnd.gzDigests.decompressRuns.Load(); runs != 1 {
		t.Fatalf("50 路冷启动并发首请求解压校验执行了 %d 次，期望只执行 1 次", runs)
	}

	// 缓存命中路径：后续请求不再触发解压校验
	for i := 0; i < 5; i++ {
		f, err := s.OpenPdndGzipArtifact(context.Background(), PdndArtifactAMD64, expectedSHA)
		if err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}
	if runs := s.pdnd.gzDigests.decompressRuns.Load(); runs != 1 {
		t.Fatalf("缓存命中后解压校验次数变为 %d，期望仍为 1", runs)
	}
}
