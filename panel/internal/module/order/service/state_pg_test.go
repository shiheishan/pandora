package service

import (
	"errors"
	"regexp"
	"slices"
	"testing"
	"time"

	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
)

// Go 里的订单状态集合与库里 orders 的 status CHECK 取值一致（两边改了一边，这里变红）。
func TestOrderStatusCheckMatchesGo(t *testing.T) {
	e, ctx := newEnv(t)
	def := e.strCol(t, ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'orders'::regclass AND conname = 'orders_status_check'`)
	if def == "" {
		t.Fatal("找不到 orders_status_check")
	}
	var inDB []string
	for _, m := range regexp.MustCompile(`'([a-z_]+)'::text`).FindAllStringSubmatch(def, -1) {
		inDB = append(inDB, m[1])
	}
	inGo := slices.Clone(FilterStatuses)
	slices.Sort(inDB)
	slices.Sort(inGo)
	if !slices.Equal(inDB, inGo) {
		t.Fatalf("库里 %v，Go 里 %v", inDB, inGo)
	}
}

// 状态只经转换表写：非法转换（待付直接履约）回 ErrStateChanged、不写库；
// 手里的订单已过时（库里已被并发改走）同样回 ErrStateChanged，库里保持别处写的状态。
func TestMoveOrderRejectsIllegalAndStale(t *testing.T) {
	e, ctx := newEnv(t)
	user := e.mkUser(t, ctx)
	planID, _, priceID := e.mkPlan(t, ctx, 2000, "month")
	c := e.buyNew(t, ctx, user, planID, priceID, Checkout{})
	pending := e.order(t, ctx, c.OrderID)
	if pending.Status != StatusPending {
		t.Fatalf("前置：应是待付，得到 %s", pending.Status)
	}
	now := time.Now().UTC()

	if _, err := e.svc.fulfil(ctx, pending, now, subsvc.Actor{Kind: subsvc.ActorSystem}); !errors.Is(err, ErrStateChanged) {
		t.Fatalf("待付直接履约应回 ErrStateChanged：%v", err)
	}
	if err := e.svc.moveOrder(ctx, pending, StatusFulfilled, map[string]any{"fulfilled_at": now}); !errors.Is(err, ErrStateChanged) {
		t.Fatalf("待付 → fulfilled 应回 ErrStateChanged：%v", err)
	}
	if got := e.order(t, ctx, c.OrderID).Status; got != StatusPending {
		t.Fatalf("非法转换不该写库，状态成了 %s", got)
	}

	if _, err := e.svc.markPaid(ctx, pending, now); err != nil {
		t.Fatalf("待付 → paid：%v", err)
	}
	if err := e.svc.moveOrder(ctx, pending, StatusExpired, map[string]any{"expired_at": now}); !errors.Is(err, ErrStateChanged) {
		t.Fatalf("过时的待付再超时应回 ErrStateChanged：%v", err)
	}
	if got := e.order(t, ctx, c.OrderID).Status; got != StatusPaid {
		t.Fatalf("过时写入不该覆盖，状态成了 %s", got)
	}
}
