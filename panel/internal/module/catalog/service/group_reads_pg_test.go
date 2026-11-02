package service

import (
	"testing"

	"github.com/google/uuid"
)

func TestGroupRefCountsPG(t *testing.T) {
	e, ctx := newEnv(t)
	ctx, _ = seedAdmin(t, ctx, e)

	g1 := seedGroup(t, ctx, e, "")
	g2 := seedGroup(t, ctx, e, "")
	g3 := seedGroup(t, ctx, e, "")

	_ = publishedPlan(t, ctx, e, publishedPlanOpts{
		Visibility:      VisibilityGroup,
		VisibleGroupIDs: []uuid.UUID{g1},
	})
	_ = publishedPlan(t, ctx, e, publishedPlanOpts{
		Visibility:      VisibilityGroup,
		VisibleGroupIDs: []uuid.UUID{g1, g2},
	})

	counts, err := e.svc.GroupRefCounts(ctx)
	if err != nil {
		t.Fatal(err)
	}

	assertRefCount(t, counts, g1, 2)
	assertRefCount(t, counts, g2, 1)
	if _, ok := counts[g3]; ok {
		t.Fatalf("未引用的组 %s 不应出现在结果里", g3)
	}
}

func assertRefCount(t *testing.T, counts map[uuid.UUID]GroupRefCount, gid uuid.UUID, plans int64) {
	t.Helper()
	c, ok := counts[gid]
	if !ok {
		t.Fatalf("组 %s 应在结果里", gid)
	}
	if c.Plans != plans {
		t.Fatalf("组 %s: 期望 plans=%d，得到 plans=%d", gid, plans, c.Plans)
	}
}

// 归档套餐不占组（照 PoolUsage）：计数只算草稿与在售；ReleaseArchivedGroupVisibility 只删归档套餐的那几行。
func TestArchivedPlanVisibilityReleasedPG(t *testing.T) {
	e, ctx := newEnv(t)
	ctx, _ = seedAdmin(t, ctx, e)
	g := seedGroup(t, ctx, e, "")

	live := publishedPlan(t, ctx, e, publishedPlanOpts{Name: "在售", Visibility: VisibilityGroup, VisibleGroupIDs: []uuid.UUID{g}})
	draft := publishedPlan(t, ctx, e, publishedPlanOpts{Name: "草稿", Draft: true, Visibility: VisibilityGroup, VisibleGroupIDs: []uuid.UUID{g}})
	gone := publishedPlan(t, ctx, e, publishedPlanOpts{Name: "归档", Visibility: VisibilityGroup, VisibleGroupIDs: []uuid.UUID{g}})
	d, err := e.svc.GetPlan(ctx, gone.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ArchivePlan(ctx, gone.ID, d.RowVersion); err != nil {
		t.Fatal(err)
	}

	counts, err := e.svc.GroupRefCounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assertRefCount(t, counts, g, 2)

	ids, err := e.svc.ReleaseArchivedGroupVisibility(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != gone.ID {
		t.Fatalf("应只释放归档套餐 %s，得到 %v", gone.ID, ids)
	}
	for _, p := range []uuid.UUID{live.ID, draft.ID} {
		if n := scanInt64(t, ctx, e, `SELECT COUNT(*)::bigint FROM plan_visible_groups WHERE plan_id = ? AND user_group_id = ?`, p, g); n != 1 {
			t.Fatalf("在售 / 草稿套餐 %s 的可见名单不该动：%d", p, n)
		}
	}
	if n := scanInt64(t, ctx, e, `SELECT COUNT(*)::bigint FROM plan_visible_groups WHERE plan_id = ?`, gone.ID); n != 0 {
		t.Fatalf("归档套餐的可见名单应已释放：%d", n)
	}
	again, err := e.svc.ReleaseArchivedGroupVisibility(ctx, g)
	if err != nil || again == nil || len(again) != 0 {
		t.Fatalf("再释放一次应得空切片：%v %v", again, err)
	}
}
