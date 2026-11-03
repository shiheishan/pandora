package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/aegispanel/aegis/internal/pkg/httpx"
)

// 域名分工：官网域名（site.url）与订阅域名各有自己的接口，这里只管通信域名（节点连面板的域名）。

type nodeDomainResponse struct {
	// URL 是当前生效的通信域名（不带末尾 /）；Stored 是后台存的，空表示在用安装时的地址 Fallback。
	URL      string `json:"url"`
	Stored   string `json:"stored"`
	Fallback string `json:"fallback"`
}

type domainsResponse struct {
	Node nodeDomainResponse `json:"node"`
}

type setDomainsRequest struct {
	// NodeURL 是通信域名；空串 = 恢复用安装时的地址
	NodeURL *string `json:"node_url"`
}

func (h *Handler) domainsView(c *gin.Context) domainsResponse {
	ctx := c.Request.Context()
	return domainsResponse{Node: nodeDomainResponse{
		URL: h.svc.NodeURL(ctx), Stored: h.svc.NodeURLStored(ctx), Fallback: h.svc.SiteURLFallback(),
	}}
}

func (h *Handler) getDomains(c *gin.Context) { httpx.OK(c, h.domainsView(c)) }

func (h *Handler) setDomains(c *gin.Context) {
	var req setDomainsRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	if req.NodeURL != nil {
		if err := h.svc.SetNodeURL(c.Request.Context(), *req.NodeURL); err != nil {
			httpx.Fail(c, err)
			return
		}
	}
	httpx.OK(c, h.domainsView(c))
}
