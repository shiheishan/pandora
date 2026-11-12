package handler

// 独立节点授权的后台接口：把某个节点单独授权给某个用户（用户详情的「独立节点」页签、节点页的「谁拥有」）。

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/aegispanel/aegis/internal/pkg/route"
)

type grantResponse struct {
	ID        string `json:"id"`
	NodeID    string `json:"node_id"`
	NodeName  string `json:"node_name"`
	UserID    string `json:"user_id"`
	UserEmail string `json:"user_email"`
	// SubscriptionID 是节点放在这个用户的哪一份；为空 = 还没放（不服务）
	SubscriptionID *string    `json:"subscription_id"`
	Source         string     `json:"source"`
	Status         string     `json:"status"`
	Effective      bool       `json:"effective"`
	ExpiresAt      *time.Time `json:"expires_at"`
	Note           string     `json:"note"`
	CreatedAt      time.Time  `json:"created_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
}

type grantListResponse struct {
	Grants []grantResponse `json:"grants"`
}

type grantCreateRequest struct {
	NodeID string `json:"node_id"`
	// ExpiresAt 是 RFC 3339 时间；不给表示长期有效
	ExpiresAt *string `json:"expires_at"`
	Note      string  `json:"note"`
	// SubscriptionID 选填：放进这个用户的哪一份；不给放他当前合格的那份
	SubscriptionID *string `json:"subscription_id"`
}

type grantPatchRequest struct {
	ExpiresAt   *string `json:"expires_at"`
	ClearExpiry bool    `json:"clear_expiry"`
	Note        *string `json:"note"`
	// SubscriptionID 非空是改放到这一份
	SubscriptionID *string `json:"subscription_id"`
}

func grantFrom(g service.Grant) grantResponse {
	return grantResponse{
		ID: g.ID.String(), NodeID: g.NodeID.String(), NodeName: g.NodeName, UserID: g.UserID.String(), UserEmail: g.UserEmail,
		SubscriptionID: idString(g.SubscriptionID), Source: g.Source, Status: g.Status, Effective: g.Effective, ExpiresAt: g.ExpiresAt, Note: g.Note,
		CreatedAt: g.CreatedAt, RevokedAt: g.RevokedAt,
	}
}

func grantListFrom(list []service.Grant) grantListResponse {
	out := make([]grantResponse, len(list))
	for i, g := range list {
		out[i] = grantFrom(g)
	}
	return grantListResponse{Grants: out}
}

// parseGrantTime 解析 RFC 3339 时间；空串与 nil 都当没给。
func parseGrantTime(raw *string) (*time.Time, error) {
	if raw == nil || *raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, *raw)
	if err != nil {
		return nil, errs.Invalid(map[string]string{"expires_at": "到期时间写成 2026-12-31T23:59:59+08:00 这样的格式"})
	}
	return &t, nil
}

func (h *Handler) listUserGrants(c *gin.Context) {
	userID, err := poolPathID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	list, err := h.svc.ListUserGrants(c.Request.Context(), userID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, grantListFrom(list))
}

func (h *Handler) listNodeGrants(c *gin.Context) {
	nodeID, err := poolPathID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	list, err := h.svc.ListNodeGrants(c.Request.Context(), nodeID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, grantListFrom(list))
}

func (h *Handler) createUserGrant(c *gin.Context) {
	userID, err := poolPathID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req grantCreateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	nodeID, err := uuid.Parse(req.NodeID)
	if err != nil {
		httpx.Fail(c, errs.Invalid(map[string]string{"node_id": "请选一个节点"}))
		return
	}
	exp, err := parseGrantTime(req.ExpiresAt)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	subID, err := grantBindFrom(req.SubscriptionID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	g, err := h.svc.CreateGrant(c.Request.Context(), service.GrantInput{NodeID: nodeID, UserID: userID, SubscriptionID: subID, ExpiresAt: exp, Note: req.Note})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.Created(c, grantFrom(g))
}

func (h *Handler) patchGrant(c *gin.Context) {
	id, err := poolPathID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req grantPatchRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	exp, err := parseGrantTime(req.ExpiresAt)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	subID, err := grantBindFrom(req.SubscriptionID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	g, err := h.svc.UpdateGrant(c.Request.Context(), id, service.GrantPatch{ExpiresAt: exp, ClearExpiry: req.ClearExpiry, Note: req.Note, SubscriptionID: subID})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, grantFrom(g))
}

func (h *Handler) revokeGrant(c *gin.Context) {
	id, err := poolPathID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.RevokeGrant(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nodeDeletedResponse{Deleted: true})
}

// registerGrants 注册独立节点授权的路由：读要登录；授权、改、收回要重新认证并防重试。
func (h *Handler) registerGrants(v1 *gin.RouterGroup, k route.Kit) {
	v1.GET("/users/:id/node-grants", k.RequireAuth, h.listUserGrants)
	v1.POST("/users/:id/node-grants", k.RequireAuth, k.Idempotency("node_grant_create"), h.createUserGrant)
	v1.GET("/nodes/:id/grants", k.RequireAuth, h.listNodeGrants)
	v1.PATCH("/node-grants/:id", k.RequireAuth, h.patchGrant)
	v1.DELETE("/node-grants/:id", k.RequireAuth, k.Idempotency("node_grant_revoke"), h.revokeGrant)
}
