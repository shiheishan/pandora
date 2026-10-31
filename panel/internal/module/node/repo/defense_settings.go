package repo

// 防御层后台开关（迁移 00072_node_defense_settings.sql，单行表）。

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// DefenseSettingsRow 是防御开关的当前值。
type DefenseSettingsRow struct {
	Mode      string     `gorm:"column:mode"`
	Level2    string     `gorm:"column:level2"`
	Level3    string     `gorm:"column:level3"`
	Level4    string     `gorm:"column:level4"`
	Level5    string     `gorm:"column:level5"`
	Revision  int64      `gorm:"column:revision"`
	UpdatedAt time.Time  `gorm:"column:updated_at"`
	UpdatedBy *uuid.UUID `gorm:"column:updated_by"`
	Note      string     `gorm:"column:note"`
}

// GetDefenseSettings 读当前开关。迁移已插入那一行，读不到按错误处理。
func (r *Repo) GetDefenseSettings(ctx context.Context) (DefenseSettingsRow, error) {
	var out DefenseSettingsRow
	err := r.d.Conn(ctx).Raw(`
		SELECT mode, level2, level3, level4, level5, revision, updated_at, updated_by, note
		  FROM node_defense_settings WHERE id`).Scan(&out).Error
	return out, err
}

// UpdateDefenseSettings 在调用方的事务里改开关，修订号加一，返回新值。取值合法性由库的 CHECK 兜底。
func (r *Repo) UpdateDefenseSettings(ctx context.Context, in DefenseSettingsRow, by *uuid.UUID, at time.Time) (DefenseSettingsRow, error) {
	var out DefenseSettingsRow
	err := r.d.Conn(ctx).Raw(`
		UPDATE node_defense_settings
		   SET mode = ?, level2 = ?, level3 = ?, level4 = ?, level5 = ?, revision = revision + 1, updated_at = ?, updated_by = ?, note = ?
		 WHERE id
		RETURNING mode, level2, level3, level4, level5, revision, updated_at, updated_by, note`,
		in.Mode, in.Level2, in.Level3, in.Level4, in.Level5, at, by, in.Note).Scan(&out).Error
	return out, err
}
