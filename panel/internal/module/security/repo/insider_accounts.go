package repo

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm/clause"

	"github.com/aegispanel/aegis/internal/module/security/model"
)

// InsertInsiderAccount 加一个内鬼账号；已在组里返回 false（不报错、不改原记录）。
func (r *Repo) InsertInsiderAccount(ctx context.Context, row model.InsiderAccount) (bool, error) {
	res := r.d.Conn(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	return res.RowsAffected > 0, res.Error
}

// ListInsiderAccounts 列出整个内鬼组，新的在前。
func (r *Repo) ListInsiderAccounts(ctx context.Context) ([]model.InsiderAccount, error) {
	var rows []model.InsiderAccount
	err := r.d.Conn(ctx).Order("created_at DESC, user_id").Find(&rows).Error
	return rows, err
}

// InsiderAccountIDs 返回整个内鬼组的账号 id（进程内快照用）。
func (r *Repo) InsiderAccountIDs(ctx context.Context) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.d.Conn(ctx).Model(&model.InsiderAccount{}).Pluck("user_id", &ids).Error
	return ids, err
}
