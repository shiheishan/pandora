package service

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 用户给自己几份排顺序：下次读列表还是他排的；没排过的在后、新买的在前；别人的、分销的、重复的一律不收且什么都不改。
func TestSetMyOrderPG(t *testing.T) {
	e := newEnv(t)
	ctx := e.txCtx()
	user := newUser(t, e, ctx)
	planID, versionID := newPlan(t, e, ctx, quotaSpec{MetricTraffic, PeriodCycle, i64(100 * gib)})
	a := provision(t, e, ctx, user, planID, versionID, "").ID
	b := provision(t, e, ctx, user, planID, versionID, "").ID
	c := provision(t, e, ctx, user, planID, versionID, "").ID
	mine := userCtx(ctx, user)

	check := func(what string, want ...uuid.UUID) {
		t.Helper()
		got, err := e.svc.MySubscriptions(mine)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]uuid.UUID, 0, len(got.Subscriptions))
		for _, s := range got.Subscriptions {
			ids = append(ids, s.ID)
		}
		if !slices.Equal(ids, want) {
			t.Fatalf("%s：得到 %v，应为 %v", what, ids, want)
		}
	}
	check("没排过按新到旧", c, b, a)

	if err := e.svc.SetMyOrder(mine, []uuid.UUID{b, a, c}); err != nil {
		t.Fatal(err)
	}
	check("排过之后", b, a, c)
	d := provision(t, e, ctx, user, planID, versionID, "").ID
	check("新买的在最后", b, a, c, d)

	other := newUser(t, e, ctx)
	foreign := provision(t, e, ctx, other, planID, versionID, "").ID
	resold, err := e.svc.Provision(ctx, Provision{
		UserID: user, PlanID: planID, PlanVersionID: versionID,
		Price: monthly(), Actor: Actor{Kind: ActorSystem}, Reseller: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]uuid.UUID{"别人的": foreign, "分销的": resold.ID, "不存在的": uuid.New()} {
		if err := e.svc.SetMyOrder(mine, []uuid.UUID{d, id}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s：%v", name, err)
		}
	}
	for name, ids := range map[string][]uuid.UUID{"空": {}, "重复": {a, a}} {
		var ae *errs.Error
		if err := e.svc.SetMyOrder(mine, ids); !errors.As(err, &ae) || ae.Fields["ids"] == "" {
			t.Fatalf("%s：%v", name, err)
		}
	}
	check("被拒的不改顺序", b, a, c, d)

	// 只给一部分：没给到的回到「没排过」，按新到旧跟在后面
	if err := e.svc.SetMyOrder(mine, []uuid.UUID{a}); err != nil {
		t.Fatal(err)
	}
	check("只排一份", a, d, c, b)
}
