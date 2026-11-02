package repo

import (
	"context"
	"sort"

	"github.com/google/uuid"
)

// GroupRefCountRow 是一个用户组被套餐可见名单引用的个数。
type GroupRefCountRow struct {
	UserGroupID uuid.UUID `gorm:"column:user_group_id"`
	Plans       int64     `gorm:"column:plans"`
}

// GroupRefCounts 统计各用户组被未归档套餐的 plan_visible_groups 引用的次数（与 PoolUsage.Plans 同口径：归档套餐不占组）。
func (r *Repo) GroupRefCounts(ctx context.Context) ([]GroupRefCountRow, error) {
	var rows []GroupRefCountRow
	if err := r.d.Conn(ctx).Raw(
		`SELECT pvg.user_group_id, count(*)::bigint AS plans FROM plan_visible_groups pvg
 JOIN plans pl ON pl.id = pvg.plan_id AND pl.status <> 'archived'
 GROUP BY pvg.user_group_id`,
	).Scan(&rows).Error; err != nil {
		return nil, mapErr(err)
	}
	if rows == nil {
		return []GroupRefCountRow{}, nil
	}
	return rows, nil
}

// DeleteArchivedGroupVisibility 删掉已归档套餐的可见名单里对这个组的引用，返回涉及的套餐 id（升序，永不为 nil）。
func (r *Repo) DeleteArchivedGroupVisibility(ctx context.Context, groupID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.d.Conn(ctx).Raw(`DELETE FROM plan_visible_groups pvg USING plans pl
 WHERE pvg.user_group_id = ? AND pl.id = pvg.plan_id AND pl.status = 'archived'
RETURNING pvg.plan_id`, groupID).Scan(&ids).Error
	if err != nil {
		return nil, mapErr(err)
	}
	if len(ids) == 0 {
		return []uuid.UUID{}, nil
	}
	sort.Slice(ids, func(i, j int) bool {
		return ids[i].String() < ids[j].String()
	})
	return ids, nil
}
