package app

import (
	"context"

	identitysvc "github.com/aegispanel/aegis/internal/module/identity/service"
	"github.com/aegispanel/aegis/internal/module/subscription/contract"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/google/uuid"
)

// identityOwnerAdapter 把 identity 的用户视图适配成 subscription 拉取所需的 Owner 契约。
type identityOwnerAdapter struct{ s *identitysvc.Service }

var _ subsvc.Owners = identityOwnerAdapter{}

func (a identityOwnerAdapter) Get(ctx context.Context, id uuid.UUID) (contract.Owner, error) {
	u, err := a.s.Get(ctx, id)
	if err != nil {
		return contract.Owner{}, err
	}
	return contract.Owner{ID: u.ID, Email: u.Email, Status: u.Status, CreatedAt: u.CreatedAt, UserGroupID: u.UserGroupID}, nil
}
