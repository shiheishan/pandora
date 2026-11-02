package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/realtime"
)

// GroupRefCount 是一个用户组被未归档套餐的可见名单引用的个数。
type GroupRefCount struct {
	Plans int64
}

// GroupRefCounts 返回各用户组的引用个数（只算草稿与在售套餐，归档套餐不占组）；没被引用的组不在结果里。
// 给后台用户组列表与删组检查用（经 app 适配器）。
func (s *Service) GroupRefCounts(ctx context.Context) (map[uuid.UUID]GroupRefCount, error) {
	rows, err := s.repo.GroupRefCounts(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]GroupRefCount, len(rows))
	for _, row := range rows {
		out[row.UserGroupID] = GroupRefCount{Plans: row.Plans}
	}
	return out, nil
}

// ReleaseArchivedGroupVisibility 删掉已归档套餐的可见名单里对这个组的引用（删组时 identity 在同一事务里、DELETE 组之前调），
// 返回涉及的套餐 id（升序，永不为 nil）。归档套餐不能编辑，不在这里放掉引用组就永远删不掉（照删池的 ReleaseArchivedPoolBindings，用户 11-02 定）。
func (s *Service) ReleaseArchivedGroupVisibility(ctx context.Context, groupID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		var err error
		ids, err = s.repo.DeleteArchivedGroupVisibility(ctx, groupID)
		if err != nil {
			return err
		}
		for _, id := range ids {
			s.catalogChanged(ctx, rtTablePlans, realtime.OpUpdate, id)
		}
		return nil
	})
	if err != nil {
		return nil, catalogErr(err)
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return ids, nil
}
