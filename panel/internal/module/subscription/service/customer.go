package service

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/module/subscription/render"
	"github.com/aegispanel/aegis/internal/module/subscription/repo"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
	"github.com/aegispanel/aegis/internal/pkg/realtime"
)

// MySubscriptions 是用户端「我的套餐」：本人的全部订阅，先按他自己排的顺序，没排过的在后、新建在前。
func (s *Service) MySubscriptions(ctx context.Context) (MySubscriptions, error) {
	p, err := principal(ctx)
	if err != nil {
		return MySubscriptions{}, err
	}
	all, plans, err := s.summarize(ctx, []uuid.UUID{p.UserID})
	if err != nil {
		return MySubscriptions{}, err
	}
	us := all[p.UserID]
	slices.SortStableFunc(us.Subscriptions, bySortPosition)
	out := MySubscriptions{Subscriptions: make([]MySubscription, 0, len(us.Subscriptions))}
	if len(us.Subscriptions) == 0 {
		return out, nil
	}
	trialSubs, err := s.repo.TrialSubscriptionIDs(ctx, []uuid.UUID{p.UserID})
	if err != nil {
		return MySubscriptions{}, subErr(err)
	}
	site, err := s.settings.Site(ctx)
	if err != nil {
		return MySubscriptions{}, err
	}
	priceSet := map[uuid.UUID]struct{}{}
	for _, sm := range us.Subscriptions {
		if sm.Price.PriceID != nil {
			priceSet[*sm.Price.PriceID] = struct{}{}
		}
	}
	prices, err := s.catalog.PricesByIDs(ctx, keys(priceSet))
	if err != nil {
		return MySubscriptions{}, err
	}
	renew, err := s.renewalPrices(ctx, us.Subscriptions)
	if err != nil {
		return MySubscriptions{}, err
	}
	// 加油包开关（release.billing.traffic_boost）对这个账号关着时不给档位：用户端三处入口按 boosts 是否为空显示，
	// 报价与建单同样由 order 按这个开关（同样带账号）拒绝，这里不给就不会出现点进去才被拒的死路
	boostOn, err := s.settings.SwitchEnabledFor(ctx, settingssvc.SwitchReleaseTrafficBoost, p.UserID)
	if err != nil {
		return MySubscriptions{}, err
	}
	now := s.clock()
	for _, sm := range us.Subscriptions {
		if !boostOn {
			sm.Boosts = []BoostTier{}
		}
		v := mySubscription(sm, plans[sm.PlanID], prices, renew, site.Name, now)
		if _, ok := trialSubs[sm.ID]; ok {
			v.IsTrial = true
		}
		out.Subscriptions = append(out.Subscriptions, v)
	}
	s.fillOnlineDevices(ctx, out.Subscriptions)
	return out, nil
}

// fillOnlineDevices 按订阅批量取在线设备数（一次调用）。计数口没装配或读失败时照常返回 0（读失败记 warn，请求已取消的只记 debug）：
// 在线数只是展示，不能让「我的套餐」整页失败。
func (s *Service) fillOnlineDevices(ctx context.Context, subs []MySubscription) {
	if len(subs) == 0 || s.online == nil {
		return
	}
	ids := make([]uuid.UUID, len(subs))
	for i := range subs {
		ids[i] = subs[i].ID
	}
	counts, err := s.online.OnlineDeviceCounts(ctx, ids)
	if err != nil {
		// 客户端断开（请求已取消）不是读失败，降到 debug；库错误、查询超时照记 warn
		if errs.IsCanceled(ctx, err) {
			plog.From(ctx).Debug("请求已取消，在线设备数按 0 显示", zap.Error(err))
		} else {
			plog.From(ctx).Warn("读取在线设备数失败，按 0 显示", zap.Error(err))
		}
		return
	}
	for i := range subs {
		subs[i].OnlineDevices = counts[subs[i].ID]
	}
}

// mySubscription 拼用户端的一份订阅。Renewable = 没停用、订阅套餐、套餐没归档且允许续费；
// Stackable = 没停用、一次性套餐、套餐没归档且接受新购（一次性不能续费，只能叠加或另开一份）。
func mySubscription(sm Summary, plan catalogsvc.Plan, prices map[uuid.UUID]catalogsvc.Price, renew renewalPrices, site string, now time.Time) MySubscription {
	v := MySubscription{Summary: sm, EffectiveDeviceLimit: sm.PlanMaxDevices}
	if sm.DeviceLimit != nil {
		v.EffectiveDeviceLimit = sm.DeviceLimit
	}
	v.NextResetAt = nextResetAt(sm.Quotas)
	v.Changeable = sm.State.AcceptsChange()
	v.Renewable = v.Changeable && plan.Kind == catalogsvc.KindSubscription && plan.AllowRenewal
	v.Stackable = v.Changeable && plan.Kind == catalogsvc.KindOneTime && plan.AllowNewPurchase
	if sm.Price.PriceID != nil {
		if pr, ok := prices[*sm.Price.PriceID]; ok {
			usable, keepUntil := renew.usable(pr, sm, now)
			v.RenewalPrice = &RenewalPrice{
				ID:              pr.ID,
				UnitAmount:      pr.UnitAmount,
				BillingInterval: pr.BillingInterval,
				IntervalCount:   pr.IntervalCount,
				Available:       usable,
				KeepUntil:       keepUntil,
			}
		}
	}
	if v.Renewable && v.RenewalPrice != nil && v.RenewalPrice.Available {
		until := RenewUntil(sm.PeriodEnd, now, v.RenewalPrice.BillingInterval, v.RenewalPrice.IntervalCount)
		v.RenewUntil = &until
	}
	label := ""
	if sm.Label != nil {
		label = *sm.Label
	}
	v.ClientName = render.ProfileName(site, label, plan.Name)
	return v
}

// renewalPrices 是「我的套餐」判原价能不能续要的：生效的保留天数（续费保持原价关着时 0）与各套餐的在售价格。
type renewalPrices struct {
	keepDays int
	active   map[uuid.UUID][]catalogsvc.Price
}

// renewalPrices 读续费保持原价的设置；开着时批量取这些订阅套餐的在售价格（一条 SQL）。
func (s *Service) renewalPrices(ctx context.Context, subs []Summary) (renewalPrices, error) {
	cfg, err := s.settings.RenewalPrice(ctx)
	if err != nil {
		return renewalPrices{}, err
	}
	out := renewalPrices{keepDays: cfg.ActiveKeepDays()}
	if out.keepDays == 0 || len(subs) == 0 {
		return out, nil
	}
	planSet := map[uuid.UUID]struct{}{}
	for _, sm := range subs {
		planSet[sm.PlanID] = struct{}{}
	}
	if out.active, err = s.catalog.ActivePricesByPlans(ctx, keys(planSet)); err != nil {
		return renewalPrices{}, err
	}
	return out, nil
}

// usable 是用户端展示用的「这份的原价档还能续」：在售且属于本套餐；续费保持原价开着时，按 catalog 的 PickRenewalPrice
// 取到的是保留的原价也算，并给出保留截止时间。真正下单时 order 经 catalog.Offer 再判一次，以那边为准。
func (r renewalPrices) usable(pr catalogsvc.Price, sm Summary, now time.Time) (bool, *time.Time) {
	if keep := catalogsvc.KeepFor(r.keepDays, sm.Price.PriceID, sm.PeriodEnd); keep != nil {
		pick, ok := catalogsvc.PickRenewalPrice(catalogsvc.RenewalPriceInput{
			PlanID: sm.PlanID, Kept: &pr, Active: r.active[sm.PlanID], Keep: keep, Now: now,
		})
		if ok && pick.Kept {
			return true, pick.KeepUntil
		}
	}
	return pr.Status == catalogsvc.PriceActive && pr.PlanID == sm.PlanID, nil
}

// nextResetAt 取会重置的流量配额行（cycle，按月重置套餐的 month）的周期末（已按 sortQuotas 排好：周期起点最晚的在前），
// 与前端显示的那一行是同一行。一次性套餐的流量不清零（只有 total 行），返回 nil。
func nextResetAt(qs []Quota) *time.Time {
	for i := range qs {
		if qs[i].Metric == MetricTraffic && (qs[i].Period == PeriodCycle || qs[i].Period == PeriodMonth) {
			return qs[i].PeriodEnd
		}
	}
	return nil
}

// SetMyLabel 给本人的一份订阅起名、改名或清除名字（label 为 nil 或空白）。不论状态都能改。
// 校验不过回 422（字段 label）；不是本人的回 404；与本人另一份重名回 409，文案点出那一份。
func (s *Service) SetMyLabel(ctx context.Context, subID uuid.UUID, label *string) (LabelResult, error) {
	p, err := principal(ctx)
	if err != nil {
		return LabelResult{}, err
	}
	norm := ""
	if label != nil {
		if norm, err = NormalizeLabel(*label); err != nil {
			return LabelResult{}, err
		}
	}
	var newLabel *string
	if norm != "" {
		newLabel = &norm
	}
	var out LabelResult
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		m, err := s.lockOwned(ctx, subID, &p.UserID)
		if err != nil {
			return err
		}
		ok, err := s.repo.SetLabel(ctx, m.ID, p.UserID, newLabel)
		if err != nil {
			return subErr(err)
		}
		if !ok {
			return s.labelTaken(ctx, p.UserID, m.ID, norm)
		}
		s.rtChanged(ctx, tableSubscriptions, realtime.OpUpdate, m.ID, m.UserID)
		site, err := s.settings.Site(ctx)
		if err != nil {
			return err
		}
		out = LabelResult{Label: newLabel, ClientName: render.ProfileName(site.Name, norm, s.planNames.get(ctx, s.catalog, m.PlanID, s.clock()))}
		return s.writeAudit(ctx, ActionLabelChanged, m.ID, map[string]any{"label": newLabel})
	})
	return out, err
}

// bySortPosition 让排过的在前（按位置），没排过的在后；两份都没排过时不分先后，由稳定排序保留创建时间倒序。
func bySortPosition(a, b Summary) int {
	switch {
	case a.SortPosition != nil && b.SortPosition != nil:
		return cmp.Compare(*a.SortPosition, *b.SortPosition)
	case a.SortPosition != nil:
		return -1
	case b.SortPosition != nil:
		return 1
	}
	return 0
}

// SetMyOrder 保存本人给自己几份订阅排的先后：ids 按新顺序给出，没给到的当作没排过（排在后面）。
// 整份覆盖，重发同一份结果不变。空列表、重复 id 回 422；有一个不是本人自己用的就回 404，什么都不改。
func (s *Service) SetMyOrder(ctx context.Context, ids []uuid.UUID) error {
	p, err := principal(ctx)
	if err != nil {
		return err
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		seen[id] = struct{}{}
	}
	if len(ids) == 0 || len(seen) != len(ids) {
		return errs.Invalid(map[string]string{"ids": "顺序里要有至少一份，且不能重复"})
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		own, err := s.repo.LockOwnSubscriptionIDs(ctx, p.UserID)
		if err != nil {
			return subErr(err)
		}
		for _, id := range own {
			delete(seen, id)
		}
		if len(seen) > 0 {
			return ErrNotFound
		}
		n, err := s.repo.SetSortPositions(ctx, p.UserID, ids)
		if err != nil {
			return subErr(err)
		}
		if n > 0 {
			// 同一账号开着的别的页面跟着重拉列表；整份列表一起变，挂在第一份上推一条就够
			s.rtChanged(ctx, tableSubscriptions, realtime.OpUpdate, ids[0], p.UserID)
		}
		return nil
	})
}

// labelTaken 是撞了同名的 409：查出占着这个名字的那一份，文案里点出它；查不到也照样 409。
func (s *Service) labelTaken(ctx context.Context, userID, subID uuid.UUID, label string) error {
	msg := "这个名字已经用在你的另一份套餐上了，换一个吧"
	other, ok, err := s.repo.SubscriptionByLabel(ctx, userID, label, subID)
	if err == nil && ok && other.Label != nil {
		if plans, perr := s.catalog.PlansByIDs(ctx, []uuid.UUID{other.PlanID}); perr == nil {
			msg = "这个名字已经用在「" + *other.Label + render.ProfileNameSeparator + plans[other.PlanID].Name + "」上了，换一个吧"
		}
	}
	e := errs.Newf(errs.Conflict, msg)
	e.Fields = map[string]string{"label": msg}
	return e
}

// NoteLinkCopied 记本人复制了某一份的订阅链接（用户端复制按钮成功后上报）。只写审计、不碰订阅；不是本人的份回 404。
func (s *Service) NoteLinkCopied(ctx context.Context, subID uuid.UUID) error {
	p, err := principal(ctx)
	if err != nil {
		return err
	}
	return s.tx.Do(ctx, func(ctx context.Context) error {
		m, err := s.loadSub(ctx, subID, &p.UserID, repo.NoLock)
		if err != nil {
			return err
		}
		return s.writeAudit(ctx, ActionLinkCopied, m.ID, nil)
	})
}
