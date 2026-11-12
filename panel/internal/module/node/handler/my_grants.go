package handler

// 门户「我的独立节点」：列出自己的独立节点（放在哪一份、到期日、状态），以及改放到另一份。

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
)

type myGrantResponse struct {
	ID       string `json:"id"`
	NodeName string `json:"node_name"`
	// SubscriptionID 是节点放在哪一份；为空 = 还没放进任何一份
	SubscriptionID *string `json:"subscription_id"`
	// State 是 active（在用）/ paused（放的那份不能用了，等改放）/ ended（已到期或已收回）
	State       string     `json:"state"`
	Source      string     `json:"source"`
	ExpiresAt   *time.Time `json:"expires_at"`
	CanRebind   bool       `json:"can_rebind"`
	BindTargets []string   `json:"bind_targets"`
}

type myGrantListResponse struct {
	Grants []myGrantResponse `json:"grants"`
}

type myGrantBindRequest struct {
	SubscriptionID string `json:"subscription_id"`
}

func idString(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}

func idStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

func portalUserID(c *gin.Context) (uuid.UUID, bool) {
	p, ok := authn.From(c.Request.Context())
	if !ok || p.UserID == uuid.Nil {
		httpx.Fail(c, errs.New(errs.Unauthorized))
		return uuid.Nil, false
	}
	return p.UserID, true
}

func (h *Handler) myGrants(c *gin.Context) {
	userID, ok := portalUserID(c)
	if !ok {
		return
	}
	list, err := h.svc.MyGrants(c.Request.Context(), userID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := myGrantListResponse{Grants: make([]myGrantResponse, len(list))}
	for i, g := range list {
		out.Grants[i] = myGrantResponse{
			ID: g.ID.String(), NodeName: g.NodeName, SubscriptionID: idString(g.SubscriptionID), State: g.State,
			Source: g.Source, ExpiresAt: g.ExpiresAt, CanRebind: g.CanRebind, BindTargets: idStrings(g.BindTargets),
		}
	}
	httpx.OK(c, out)
}

func (h *Handler) bindMyGrant(c *gin.Context) {
	userID, ok := portalUserID(c)
	if !ok {
		return
	}
	id, err := poolPathID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req myGrantBindRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	subID, err := uuid.Parse(req.SubscriptionID)
	if err != nil || subID == uuid.Nil {
		httpx.Fail(c, errs.Invalid(map[string]string{"subscription_id": "请选一份套餐"}))
		return
	}
	if err := h.svc.BindMyGrant(c.Request.Context(), userID, id, subID); err != nil {
		httpx.Fail(c, err)
		return
	}
	h.myGrants(c)
}

// grantBindFrom 解析后台授权请求里选填的 subscription_id：空串与 nil 都当没给。
func grantBindFrom(raw *string) (*uuid.UUID, error) {
	if raw == nil || *raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(*raw)
	if err != nil || id == uuid.Nil {
		return nil, errs.Invalid(map[string]string{"subscription_id": "格式不正确"})
	}
	return &id, nil
}
