package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// ImportedInvite 是迁入工具给出的一个旧系统邀请码（V-79）：旧码原样保留，老链接继续能用。
type ImportedInvite struct {
	OwnerID    uuid.UUID
	Code       string
	VisitCount int64
	CreatedAt  time.Time
}

// ImportInvites 批量写入迁入的邀请码，已存在的码（库里按大小写不敏感判重）跳过，返回新写入的条数。在 ctx 的事务里执行。
// 来源渠道记 channel，方便后台区分；码不限次数、不过期，状态有效。
func (s *Service) ImportInvites(ctx context.Context, channel string, in []ImportedInvite) (int64, error) {
	var added int64
	for _, i := range in {
		code := strings.TrimSpace(i.Code)
		if len(code) < 4 || len(code) > 32 || i.OwnerID == uuid.Nil {
			return added, errs.Invalid(map[string]string{"code": "邀请码或所有者不合格"})
		}
		ok, err := s.repo.InsertImportedInvite(ctx, i.OwnerID, code, i.VisitCount, channel, i.CreatedAt)
		if err != nil {
			return added, err
		}
		if ok {
			added++
		}
	}
	return added, nil
}
