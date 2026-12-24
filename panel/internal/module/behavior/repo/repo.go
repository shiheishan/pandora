// Package repo 是 behavior 模块唯一使用 GORM 的数据访问层：behavior_events 的写入与保留期清理。
// 彻底删除用户时他的行由库函数 purge_user_data 清（迁移 00251），不经这里。
// 本表的约束都由 service 先校验过，违例是程序错误，所以没有约束哨兵表。
package repo

import (
	"context"
	"time"

	"github.com/aegispanel/aegis/internal/module/behavior/model"
	"github.com/aegispanel/aegis/internal/pkg/db"
)

// Repo 是 behavior_events 的 GORM 访问入口。
type Repo struct{ d *db.DB }

// New 构造 Repo。
func New(d *db.DB) *Repo { return &Repo{d: d} }

// Insert 一条多值 INSERT 落一批事件；空批不查库。
func (r *Repo) Insert(ctx context.Context, rows []model.Event) error {
	if len(rows) == 0 {
		return nil
	}
	return r.d.Conn(ctx).Create(&rows).Error
}

// Written 数 since 之后写入的行：全部的，与其中没登录的。走 behavior_events_at_idx；写入预算每分钟查一次，
// 要数的行不超过预算加一分钟的写入。
func (r *Repo) Written(ctx context.Context, since time.Time) (total, anonymous int64, err error) {
	var n struct{ Total, Anonymous int64 }
	err = r.d.Conn(ctx).Raw(
		`SELECT count(*) AS total, count(*) FILTER (WHERE user_id IS NULL) AS anonymous
		   FROM behavior_events WHERE at >= ?`, since).Scan(&n).Error
	return n.Total, n.Anonymous, err
}

// Purge 删 at 早于 before 的事件，最多 batch 行（保留期任务分批调）。走 behavior_events_at_idx。
func (r *Repo) Purge(ctx context.Context, before time.Time, batch int) (int64, error) {
	res := r.d.Conn(ctx).Exec(
		`DELETE FROM behavior_events WHERE id IN (
		   SELECT id FROM behavior_events WHERE at < ? ORDER BY at LIMIT ?)`, before, batch)
	return res.RowsAffected, res.Error
}
