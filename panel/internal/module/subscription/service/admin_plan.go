package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	"github.com/aegispanel/aegis/internal/module/subscription/model"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/realtime"
)

// ActionPlanChangedByAdmin 是后台直接给一份订阅换套餐的审计动作。
const ActionPlanChangedByAdmin = "subscription.plan_changed_by_admin"

var (
	// ErrAdminPlanSame 是换成它现在的套餐。
	ErrAdminPlanSame = errs.Newf(errs.Conflict, "这一份已经是这个套餐")
	// ErrAdminPlanEnded 是给已停用（续费窗口已关）的订阅换套餐。
	ErrAdminPlanEnded = errs.Newf(errs.Conflict, "这一份已停用，不能再改")
)

// AdminPlanChangeResult 是后台换套餐的结果。
type AdminPlanChangeResult struct {
	SubscriptionID uuid.UUID
	UserID         uuid.UUID
	FromPlanID     uuid.UUID
	ToPlanID       uuid.UUID
	ToVersionID    uuid.UUID
	// PriceID 是换过去后的续费价格档（目标套餐里同周期的在售档）；nil = 没有对应档，用户续费时自己选。
	PriceID *uuid.UUID
	// DeviceLimit 是换完后这一份的设备数覆盖（nil = 跟随套餐）。
	DeviceLimit *int
}

// AdminChangePlan 把一份订阅直接换到另一个套餐（用户 2026-11-10 定：选目标套餐即换，其余一律不变）：
// 只改套餐与锁定版本（目标套餐的当前版本），到期、配额行（上限、已用、送的量）、凭据都不动，可用线路随新套餐变；
// 设备数原来跟随套餐、换过去会变时，把原来的值写进这一份的设备数覆盖，保持不变。不产生订单、不动钱。
// 只能换成同类型、同流量重置方式的套餐（配额行的周期形状随类型走，跨类型要重建配额，那是用户下单换套餐的路子）。
// 不弹授权、不填原因：原因由系统生成写进审计（「管理员调整：套餐 A→B」）；用户端不显示调整字样。
// 限速与下个周期的流量上限仍跟随新套餐（长期覆盖是后续一步）。
func (s *Service) AdminChangePlan(ctx context.Context, subID, planID uuid.UUID) (AdminPlanChangeResult, error) {
	p, err := adminPrincipal(ctx)
	if err != nil {
		return AdminPlanChangeResult{}, err
	}
	target, err := s.catalog.GetPlan(ctx, planID)
	if err != nil {
		if errors.Is(err, catalogsvc.ErrNotFound) {
			return AdminPlanChangeResult{}, errs.Invalid(map[string]string{"plan_id": "套餐不存在"})
		}
		return AdminPlanChangeResult{}, err
	}
	if target.CurrentVersionID == nil {
		return AdminPlanChangeResult{}, errs.Invalid(map[string]string{"plan_id": "这个套餐还没有发布过版本，不能换过去"})
	}
	newVersion, err := s.versionFor(ctx, target.ID, *target.CurrentVersionID)
	if err != nil {
		return AdminPlanChangeResult{}, err
	}

	var out AdminPlanChangeResult
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		m, err := s.lockForAdmin(ctx, subID)
		if err != nil {
			return err
		}
		if StateAt(m.Status, m.CurrentPeriodEnd, m.RenewalClosedAt, s.clock()) == StateEnded {
			return ErrAdminPlanEnded
		}
		if m.PlanID == target.ID {
			return ErrAdminPlanSame
		}
		from, err := s.planOf(ctx, m.PlanID)
		if err != nil {
			return err
		}
		if from.Kind != target.Kind || from.TrafficReset != target.TrafficReset {
			return errs.Invalid(map[string]string{"plan_id": "只能换成同类型、同流量重置方式的套餐（" + planShape(from) + "）"})
		}
		vs, err := s.catalog.VersionsByIDs(ctx, []uuid.UUID{m.PlanVersionID})
		if err != nil {
			return err
		}
		oldVersion, ok := vs[m.PlanVersionID]
		if !ok {
			return ErrVersionUnavailable
		}

		priceID := samePeriodPrice(target.Prices, m)
		deviceLimit := m.DeviceLimit
		if deviceLimit == nil && !eqPtr(oldVersion.MaxDevices, newVersion.MaxDevices) {
			deviceLimit = frozenDevices(oldVersion.MaxDevices)
		}
		ok, err = s.repo.UpdateSubscription(ctx, m.ID, m.Status, map[string]any{
			"plan_id":         target.ID,
			"plan_version_id": newVersion.ID,
			"price_id":        priceID,
			"device_limit":    deviceLimit,
		})
		if err != nil {
			return subErr(err)
		}
		if !ok {
			return ErrStateChanged
		}
		s.rtChanged(ctx, tableSubscriptions, realtime.OpUpdate, m.ID, m.UserID)
		s.notifyRoster(ctx, m.ID)

		reason := "管理员调整：套餐 " + from.Name + "→" + target.Name
		status := m.Status
		if err := s.writeEvent(ctx, m.ID, EventPlanChanged, &status, m.Status, actorFrom(p), nil, map[string]any{
			"from_plan_id":         m.PlanID,
			"from_plan_version_id": m.PlanVersionID,
			"to_plan_id":           target.ID,
			"to_plan_version_id":   newVersion.ID,
			"previous_end":         m.CurrentPeriodEnd,
			"period_end":           m.CurrentPeriodEnd,
			"source":               "admin",
		}); err != nil {
			return err
		}
		if err := s.writeAudit(ctx, ActionPlanChangedByAdmin, m.ID, map[string]any{
			"user_id":              m.UserID.String(),
			"from_plan_id":         m.PlanID.String(),
			"from_plan":            from.Name,
			"from_plan_version_id": m.PlanVersionID.String(),
			"to_plan_id":           target.ID.String(),
			"to_plan":              target.Name,
			"to_plan_version_id":   newVersion.ID.String(),
			"price_before":         m.PriceID,
			"price_after":          priceID,
			"device_limit_before":  m.DeviceLimit,
			"device_limit_after":   deviceLimit,
			"reason":               reason,
		}); err != nil {
			return err
		}
		out = AdminPlanChangeResult{
			SubscriptionID: m.ID,
			UserID:         m.UserID,
			FromPlanID:     m.PlanID,
			ToPlanID:       target.ID,
			ToVersionID:    newVersion.ID,
			PriceID:        priceID,
			DeviceLimit:    deviceLimit,
		}
		return nil
	})
	return out, err
}

// samePeriodPrice 在目标套餐的在售价格里找与这一份续费周期相同的一档；没有回 nil（续费时用户自己选）。
func samePeriodPrice(prices []catalogsvc.Price, m model.Subscription) *uuid.UUID {
	for _, pr := range prices {
		if pr.Status == catalogsvc.PriceActive && pr.BillingInterval == m.SnapshotInterval && pr.IntervalCount == m.SnapshotIntervalCount {
			id := pr.ID
			return &id
		}
	}
	return nil
}

// frozenDevices 把版本的设备上限（nil = 不限）写成订阅覆盖的形状（0 = 不限）。
func frozenDevices(v *int) *int {
	n := 0
	if v != nil {
		n = *v
	}
	return &n
}

// planShape 是套餐类型与流量重置方式的中文说明，拒绝跨类型换套餐时告诉管理员现在是哪一类。
func planShape(p catalogsvc.Plan) string {
	switch {
	case p.Kind == catalogsvc.KindOneTime:
		return "现在是一次性套餐"
	case p.TrafficReset == catalogsvc.TrafficResetMonth:
		return "现在是每月重置流量的订阅套餐"
	default:
		return "现在是按计费周期重置流量的订阅套餐"
	}
}
