package service

// 节点端一键安装的分发：产物白名单、打开与校验和、安装脚本渲染。
// 面板自己发二进制（落地机只需要面板地址，不需要任何代码仓库凭据）；产物名只认白名单，公开端点不拼用户给的路径。

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"

	"github.com/aegispanel/aegis/internal/pkg/errs"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
)

//go:embed pdnd_install.sh.tmpl
var pdndInstallTemplate string

// pdndOriginPlaceholder 是模板里的面板地址占位符。
const pdndOriginPlaceholder = "@@PANEL_ORIGIN@@"

// PdndArtifactAMD64 / PdndArtifactARM64 是仅有的两个可下载产物名。
const (
	PdndArtifactAMD64 = "pandora-native-linux-amd64"
	PdndArtifactARM64 = "pandora-native-linux-arm64"
)

// errPdndArtifactMissing 是产物不在磁盘上：消息不带目录路径。
var errPdndArtifactMissing = errs.Newf(errs.NotFound, "节点端安装包还没放到面板上，请联系管理员")

// pdndOriginSafe 是能原样写进 bash 双引号字符串的字符（没有 $、`、"、\、空白）。
var pdndOriginSafe = regexp.MustCompile(`^[A-Za-z0-9._~:/\[\]-]+$`)

type pdndDist struct {
	dir       string
	origin    string // 规范化后的面板地址；originErr 非空时为空
	originErr error
	digests   *pdndDigestCache
	gzDigests *pdndDigestCache // 预压缩 .gz 按（大小、修改时间）缓存其解压后的 SHA-256，防陈旧 .gz 错配
	files     *pdndFileCache   // 发布清单与签名的原字节缓存，pdnd_manifest.go
}

// pdndDigestCache 按（大小、修改时间）缓存产物的 SHA-256：公开的校验和接口不能每个匿名请求都把几十 MB 读一遍。
// 发布时整份替换文件，大小或修改时间必变；万一都没变（同大小且保留了旧时间戳），最坏是旧摘要配新文件，安装端校验失败、不会装错。
type pdndDigestCache struct {
	mu      sync.Mutex
	entries map[string]pdndDigest
	flight  singleflight.Group
	// decompressRuns 记录冷启动或文件变更后真正执行预压缩 .gz 解压校验的次数。
	decompressRuns atomic.Int64
}

type pdndDigest struct {
	size    int64
	modTime time.Time
	hex     string
}

// UsePdndDist 只在启动装配时调用：dir 是二进制目录，publicBaseURL 是 config 的 public_base_url。
func (s *Service) UsePdndDist(dir, publicBaseURL string) {
	d := pdndDist{
		dir:       dir,
		digests:   &pdndDigestCache{entries: map[string]pdndDigest{}},
		gzDigests: &pdndDigestCache{entries: map[string]pdndDigest{}},
		files:     &pdndFileCache{entries: map[string]pdndFile{}},
	}
	d.origin, d.originErr = pdndOrigin(publicBaseURL)
	s.pdnd = d
}

// PdndArtifactAllowed 产物白名单：只认上面两个确切的名字。
func PdndArtifactAllowed(name string) bool {
	switch name {
	case PdndArtifactAMD64, PdndArtifactARM64:
		return true
	}
	return false
}

// PdndArtifact 是打开的产物文件，调用方负责 Close。
type PdndArtifact struct {
	File    *os.File
	Size    int64
	ModTime time.Time
	SHA256  string // 小写 hex；handler 拿它做强 ETag，CDN 重新验证时二进制与校验和不会错配
}

// OpenPdndArtifact 打开白名单里的产物并带上（缓存的）摘要；文件读位置在开头。
func (s *Service) OpenPdndArtifact(ctx context.Context, name string) (*PdndArtifact, error) {
	if !PdndArtifactAllowed(name) {
		return nil, errs.New(errs.NotFound)
	}
	// 没装配目录时不能落到相对路径（进程工作目录）上去
	if s.pdnd.dir == "" {
		return nil, errPdndArtifactMissing
	}
	// 名字已过白名单；OpenInRoot 再保证打开的文件跑不出分发目录（含符号链接）
	f, err := os.OpenInRoot(s.pdnd.dir, name)
	if err != nil {
		// 不存在之外的原因（权限、指向目录外的符号链接）对外同样是 404，但要留日志给运维
		if !errors.Is(err, os.ErrNotExist) {
			plog.From(ctx).Warn("打开节点端安装包失败", zap.String("artifact", name), zap.Error(err))
		}
		return nil, errPdndArtifactMissing
	}
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		_ = f.Close()
		if err != nil {
			plog.From(ctx).Warn("读取节点端安装包信息失败", zap.String("artifact", name), zap.Error(err))
		}
		return nil, errPdndArtifactMissing
	}
	sum, err := s.pdnd.digest(name, f, info)
	if err != nil {
		_ = f.Close()
		return nil, errs.Wrap(errs.Internal, err)
	}
	return &PdndArtifact{File: f, Size: info.Size(), ModTime: info.ModTime(), SHA256: sum}, nil
}

// digest 取产物摘要：（大小、修改时间）没变就用缓存，否则读一遍算并把读位置倒回开头。
func (d pdndDist) digest(name string, f *os.File, info os.FileInfo) (string, error) {
	if d.digests != nil {
		d.digests.mu.Lock()
		e, ok := d.digests.entries[name]
		d.digests.mu.Unlock()
		if ok && e.size == info.Size() && e.modTime.Equal(info.ModTime()) {
			return e.hex, nil
		}
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if d.digests != nil {
		d.digests.mu.Lock()
		d.digests.entries[name] = pdndDigest{size: info.Size(), modTime: info.ModTime(), hex: sum}
		d.digests.mu.Unlock()
	}
	return sum, nil
}

// OpenPdndGzipArtifact 打开分发目录里构建期预生成的 <name>.gz（只读，绝不往 DistDir 写文件），
// 并校验其解压后的 SHA-256 必须等于 expectedSHA（有发布清单时也须等于清单里的摘要）；不存在或摘要不符返回错误由调用方回退。
func (s *Service) OpenPdndGzipArtifact(ctx context.Context, name, expectedSHA string) (*os.File, error) {
	if !PdndArtifactAllowed(name) || s.pdnd.dir == "" || expectedSHA == "" {
		return nil, os.ErrNotExist
	}
	if t := s.PdndTarget(ctx); len(t.Artifacts) > 0 {
		for _, art := range t.Artifacts {
			if art.File == name && art.SHA256 != "" && art.SHA256 != expectedSHA {
				return nil, errors.New("pdnd artifact digest differs from manifest")
			}
		}
	}
	gzName := name + ".gz"
	f, err := os.OpenInRoot(s.pdnd.dir, gzName)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || info.IsDir() || info.Size() == 0 {
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		return nil, os.ErrNotExist
	}
	sum, err := s.pdnd.gzipUncompressedDigest(gzName, f, info)
	if err != nil || sum != expectedSHA {
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		return nil, errors.New("precompressed gzip uncompressed digest mismatch")
	}
	return f, nil
}

// maxPdndArtifactBytes 是预压缩 .gz 校验解压摘要时的字节上限（与节点端 MaxBinaryBytes 同级余量，防损坏压缩包无限膨胀）。
const maxPdndArtifactBytes = 256 << 20

func (d pdndDist) gzipUncompressedDigest(gzName string, f *os.File, info os.FileInfo) (string, error) {
	if d.gzDigests == nil {
		return computeGzipUncompressedDigest(f)
	}
	if sum, ok := d.gzDigests.lookup(gzName, info); ok {
		return sum, nil
	}
	v, err, _ := d.gzDigests.flight.Do(gzName, func() (any, error) {
		if sum, ok := d.gzDigests.lookup(gzName, info); ok {
			return pdndDigest{size: info.Size(), modTime: info.ModTime(), hex: sum}, nil
		}
		d.gzDigests.decompressRuns.Add(1)
		sum, err := computeGzipUncompressedDigest(f)
		if err != nil {
			return pdndDigest{}, err
		}
		entry := pdndDigest{size: info.Size(), modTime: info.ModTime(), hex: sum}
		d.gzDigests.mu.Lock()
		d.gzDigests.entries[gzName] = entry
		d.gzDigests.mu.Unlock()
		return entry, nil
	})
	if err != nil {
		return "", err
	}
	got := v.(pdndDigest)
	if got.size == info.Size() && got.modTime.Equal(info.ModTime()) {
		return got.hex, nil
	}
	// 极端并发下在飞校验期间磁盘上的 .gz 已被新版本替换：对当前句柄再核一次，避免新文件配旧摘要。
	d.gzDigests.decompressRuns.Add(1)
	sum, err := computeGzipUncompressedDigest(f)
	if err != nil {
		return "", err
	}
	d.gzDigests.mu.Lock()
	d.gzDigests.entries[gzName] = pdndDigest{size: info.Size(), modTime: info.ModTime(), hex: sum}
	d.gzDigests.mu.Unlock()
	return sum, nil
}

func (c *pdndDigestCache) lookup(name string, info os.FileInfo) (string, bool) {
	c.mu.Lock()
	e, ok := c.entries[name]
	c.mu.Unlock()
	if ok && e.size == info.Size() && e.modTime.Equal(info.ModTime()) {
		return e.hex, true
	}
	return "", false
}

func computeGzipUncompressedDigest(f *os.File) (string, error) {
	zr, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	written, copyErr := io.Copy(h, io.LimitReader(zr, maxPdndArtifactBytes+1))
	closeErr := zr.Close()
	if copyErr != nil {
		return "", copyErr
	}
	if written > maxPdndArtifactBytes {
		return "", errors.New("precompressed gzip exceeds max artifact size")
	}
	if closeErr != nil {
		return "", closeErr
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// PdndChecksum 返回 "<64 位小写 hex>  <name>\n"（两个空格，与 sha256sum 输出一致）。
func (s *Service) PdndChecksum(ctx context.Context, name string) (string, error) {
	a, err := s.OpenPdndArtifact(ctx, name)
	if err != nil {
		return "", err
	}
	_ = a.File.Close()
	return fmt.Sprintf("%s  %s\n", a.SHA256, name), nil
}

// PdndInstallScript 返回渲染好的安装脚本；默认下载源与一键安装、在线升级同口径：设了通信域名就用它，没设用配置的 public_base_url。
func (s *Service) PdndInstallScript(ctx context.Context) (string, error) {
	if s.pdnd.originErr != nil {
		return "", errs.Wrap(errs.Unavailable, s.pdnd.originErr)
	}
	if s.pdnd.origin == "" {
		return "", errs.Wrap(errs.Unavailable, errors.New("节点端安装分发没有装配（UsePdndDist）"))
	}
	origin := s.pdnd.origin
	if base := s.installBaseURL(ctx); base != "" {
		origin = base
	}
	return strings.ReplaceAll(pdndInstallTemplate, pdndOriginPlaceholder, origin), nil
}

// pdndOrigin 把 public_base_url 规范成写进安装脚本的面板地址：https（本机开发可用回环 http）、
// 无用户信息与查询片段、去掉末尾 /，且只含 pdndOriginSafe 里的字符。
func pdndOrigin(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("public_base_url 不能为空")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("public_base_url 不是合法 URL：%w", err)
	}
	if u.User != nil {
		return "", errors.New("public_base_url 不能包含用户名或密码")
	}
	if u.RawQuery != "" {
		return "", errors.New("public_base_url 不能包含查询参数")
	}
	if u.Fragment != "" {
		return "", errors.New("public_base_url 不能包含片段")
	}
	if u.ForceQuery {
		return "", errors.New("public_base_url 格式无效")
	}
	if u.Opaque != "" {
		return "", errors.New("public_base_url 不能使用不透明 URL")
	}
	if u.Host == "" {
		return "", errors.New("public_base_url 缺少主机")
	}
	scheme := strings.ToLower(u.Scheme)
	host := u.Hostname()
	switch scheme {
	case "https":
	case "http":
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			return "", errors.New("非本机开发时 public_base_url 必须使用 https")
		}
	default:
		return "", errors.New("public_base_url 的协议必须是 https，或本机开发用的 http")
	}
	out := scheme + "://" + u.Host + strings.TrimSuffix(u.EscapedPath(), "/")
	if !pdndOriginSafe.MatchString(out) {
		return "", errors.New("public_base_url 含有不能写进安装脚本的字符")
	}
	return out, nil
}
