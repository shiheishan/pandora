package service

import (
	"context"
	"errors"
	"time"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	"github.com/aegispanel/aegis/internal/module/identity/model"
	"github.com/aegispanel/aegis/internal/module/identity/repo"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// ImportedUser 是迁入工具给出的一个账号。
type ImportedUser struct {
	Email       string
	BcryptHash  string
	Banned      bool
	CreatedAt   time.Time
	LastLoginAt *time.Time
	AdminNote   string
}

// ImportUser 建一个迁入的账号：邮箱视为已验证，口令只带旧 bcrypt 哈希（登录时换 Argon2id），保留原注册与最近登录时间。
// 邮箱已存在回 Conflict（迁入工具据此跳过，重跑不重复建）。在 ctx 的事务里执行。
func (s *Service) ImportUser(ctx context.Context, in ImportedUser) (User, error) {
	email := normalizeEmail(in.Email)
	if !ValidEmail(email) {
		return User{}, errEmailInvalid()
	}
	status := StatusActive
	if in.Banned {
		status = StatusBanned
	}
	verified := in.CreatedAt
	u := model.User{
		Email:           email,
		Status:          status,
		EmailVerifiedAt: &verified,
		LastLoginAt:     in.LastLoginAt,
		CreatedAt:       in.CreatedAt,
	}
	if in.AdminNote != "" {
		u.AdminNote = &in.AdminNote
	}
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		if err := s.repo.InsertUser(ctx, &u); err != nil {
			if errors.Is(err, repo.ErrDuplicate) {
				return errs.Newf(errs.Conflict, "该邮箱已存在")
			}
			return err
		}
		if err := s.markReregistered(ctx, u.ID, u.Email); err != nil {
			return err
		}
		if err := s.ImportLegacyBcrypt(ctx, u.ID, in.BcryptHash, s.now()); err != nil {
			return err
		}
		return s.writeAudit(ctx, auditsvc.Event{
			Action:       ActionCreated,
			ResourceType: ResourceUser,
			ResourceID:   &u.ID,
			Data:         map[string]any{"via": "import-xboard"},
		})
	})
	if err != nil {
		return User{}, err
	}
	return toUser(u), nil
}
