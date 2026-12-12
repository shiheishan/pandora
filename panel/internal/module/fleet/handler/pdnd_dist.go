// 节点端一键安装由面板自己分发二进制，落地机只需面板地址，不必持有 GitHub 凭据。
// 产物名白名单防止公开端点被拼路径读任意文件；校验和在 HTTPS 之外再证明拿到的就是面板发的那个；
// 安装脚本不含秘密，可公开下发。
package handler

import (
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/aegispanel/aegis/internal/module/fleet/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
)

// registerPdndDist 注册节点端一键安装的公开路由（public 引擎根路径，不登录）。
func (h *Handler) registerPdndDist(r gin.IRoutes) {
	r.GET("/pdnd/install.sh", h.pdndInstallScript)
	r.GET("/pdnd/bin/:name", h.pdndBinary)
	r.GET("/pdnd/sha256/:name", h.pdndChecksum)
}

func (h *Handler) pdndInstallScript(c *gin.Context) {
	script, err := h.svc.PdndInstallScript(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Header("Content-Type", "text/x-shellscript; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/x-shellscript; charset=utf-8", []byte(script))
}

func (h *Handler) pdndBinary(c *gin.Context) {
	name := c.Param("name")
	if !service.PdndArtifactAllowed(name) {
		httpx.Fail(c, errs.New(errs.NotFound))
		return
	}
	if !h.tryAcquireDownload() {
		// 并发满载回 503 + 带随机抖动的 Retry-After（5–15 秒），节点端 download.go 识别 503 与 Retry-After 自动退避重试，
		// 防止多节点同秒下载把产物灌进内核套接字发送缓冲（sk_wmem_queued 记在 serve cgroup 上触发 OOM）。
		retryAfter := 5 + rand.IntN(11) //nolint:gosec // G404：仅用于退避秒数随机抖动，非安全用途
		c.Header("Retry-After", strconv.Itoa(retryAfter))
		c.Header("Cache-Control", "no-store")
		httpx.Fail(c, errs.Newf(errs.Unavailable, "节点端安装包下载繁忙，请稍后重试"))
		return
	}
	defer h.releaseDownload()

	a, err := h.svc.OpenPdndArtifact(c.Request.Context(), name)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	defer a.File.Close()
	c.Header("Content-Type", "application/octet-stream")
	// 文件名不带版本：每次都要重新验证，强 ETag 用内容摘要，CDN 不会拿旧二进制配新校验和
	c.Header("Cache-Control", "no-cache")
	c.Header("ETag", `"`+a.SHA256+`"`)
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", name))
	c.Header("Vary", "Accept-Encoding")
	if acceptsGzip(c.GetHeader("Accept-Encoding")) {
		gzFile, err := h.svc.OpenPdndGzipArtifact(c.Request.Context(), name, a.SHA256)
		if err != nil {
			gzFile, err = gzipArtifactFile("", a.SHA256, a.File)
		}
		if err == nil {
			defer gzFile.Close()
			// 压缩表示用另一个 ETag，缓存里原文与压缩版互不串
			c.Header("ETag", `"`+a.SHA256+`-gzip"`)
			c.Header("Content-Encoding", "gzip")
			http.ServeContent(c.Writer, c.Request, name, a.ModTime, gzFile)
			return
		}
		if _, err := a.File.Seek(0, io.SeekStart); err != nil {
			httpx.Fail(c, err)
			return
		}
	}
	http.ServeContent(c.Writer, c.Request, name, a.ModTime, a.File)
}

func (h *Handler) pdndChecksum(c *gin.Context) {
	name := c.Param("name")
	body, err := h.svc.PdndChecksum(c.Request.Context(), name)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(body))
}
