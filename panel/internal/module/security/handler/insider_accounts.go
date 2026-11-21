package handler

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/security/service"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/aegispanel/aegis/internal/pkg/route"
)

// InsiderAccountService 是内鬼组用到的 service 方法。
type InsiderAccountService interface {
	AddInsiderAccount(ctx context.Context, userID uuid.UUID, reason string) (bool, error)
	ListInsiderAccounts(ctx context.Context) ([]service.InsiderAccount, error)
}

// 内鬼组只增不删：没有移出接口。入组会换掉该账号全部订阅的节点身份，所以挂幂等；读只要登录。
func (h *Handler) registerInsiderAccounts(v1 *gin.RouterGroup, k route.Kit) {
	v1.GET("/guard/insider-accounts", k.RequireAuth, h.listInsiderAccounts)
	v1.POST("/guard/insider-accounts", k.RequireAuth, k.Idempotency("guard_insider_account_add"), h.addInsiderAccount)
}

type insiderAccountDTO struct {
	UserID    uuid.UUID `json:"user_id"`
	Email     string    `json:"email"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

type insiderAccountsResponse struct {
	Accounts []insiderAccountDTO `json:"accounts"`
}

func (h *Handler) listInsiderAccounts(c *gin.Context) {
	rows, err := h.svc.ListInsiderAccounts(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := insiderAccountsResponse{Accounts: make([]insiderAccountDTO, 0, len(rows))}
	for _, r := range rows {
		out.Accounts = append(out.Accounts, insiderAccountDTO(r))
	}
	httpx.OK(c, out)
}

type addInsiderAccountRequest struct {
	UserID uuid.UUID `json:"user_id"`
	Reason string    `json:"reason"`
}

type addInsiderAccountResponse struct {
	Added bool `json:"added"`
}

func (h *Handler) addInsiderAccount(c *gin.Context) {
	var req addInsiderAccountRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	added, err := h.svc.AddInsiderAccount(c.Request.Context(), req.UserID, req.Reason)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.Created(c, addInsiderAccountResponse{Added: added})
}
