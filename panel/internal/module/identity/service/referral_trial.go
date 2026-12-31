package service

// 老带新试用：后台「试用只给带邀请码注册的人」（settings 的 signup.trial_referral_only）开着时，
// 注册试用只给用个人邀请码注册、且过了三道防刷的人：邀请人付过费、邀请人这个自然月（站点时区）送出不满 5 个、
// 邀请人和被邀请人不同源（审计里的来源地址，与佣金同源复核同一个方法）。不满足时照常注册，只是不送。
// 关着时与以前一样：开了试用就人人送。
// 月份只看邀请关系的绑定时刻（referrals.bound_at）：本次注册算进它绑定的那个月，名额数那个月里绑定、且领过试用的人。
// 不另用发放时刻或进程时钟切月，否则月底等锁跨月时，同一笔会被两边都漏掉。

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
)

// ReferralTrialMonthlyMax 是一个邀请人每个自然月最多送出的试用名额。
const ReferralTrialMonthlyMax = 5

// 不送试用的原因，只进日志（看哪一道挡得多）。
const (
	trialSkipNoReferrer  = "no_personal_invite"
	trialSkipUnpaid      = "referrer_unpaid"
	trialSkipMonthlyFull = "referrer_monthly_full"
	trialSkipSameSource  = "same_source"
)

// grantSignupTrial 在注册事务里开试用（调用方已判过试用开着）。referrer 是个人邀请码的主人，没有为 nil。
// 要放在注册审计与邀请关系都写完之后：同源检查要看到新用户这次注册的来源地址，月份按邀请关系的绑定时刻切。
func (s *Service) grantSignupTrial(ctx context.Context, cfg settingssvc.Signup, userID uuid.UUID, referrer *uuid.UUID) error {
	if cfg.TrialReferralOnly {
		skip, err := s.referralTrialSkip(ctx, userID, referrer)
		if err != nil {
			return err
		}
		if skip != "" {
			plog.From(ctx).Info("老带新试用不送",
				zap.String("user_id", userID.String()), zap.String("reason", skip))
			return nil
		}
	}
	g, err := s.needTrials()
	if err != nil {
		return err
	}
	return g.GrantSignupTrial(ctx, userID, *cfg.TrialPlanID, cfg.TrialHours)
}

// referralTrialSkip 返回不送的原因，""= 送。拿着邀请人的咨询锁数名额，锁到注册事务提交。
func (s *Service) referralTrialSkip(ctx context.Context, userID uuid.UUID, referrer *uuid.UUID) (string, error) {
	if referrer == nil {
		return trialSkipNoReferrer, nil
	}
	if s.orders == nil || s.trials == nil {
		return "", errs.Wrap(errs.Internal, errNotWired)
	}
	paid, err := s.orders.HasPaidOrder(ctx, *referrer)
	if err != nil {
		return "", err
	}
	if !paid {
		return trialSkipUnpaid, nil
	}
	if err := s.repo.LockReferralTrials(ctx, *referrer); err != nil {
		return "", err
	}
	boundAt, ok, err := s.repo.ReferralBoundAt(ctx, userID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errs.Wrap(errs.Internal, errors.New("老带新试用：新用户没有邀请关系")) // 调用方先写了邀请关系才会走到这里
	}
	left, err := s.referralTrialsLeft(ctx, *referrer, boundAt)
	if err != nil {
		return "", err
	}
	if left <= 0 {
		return trialSkipMonthlyFull, nil
	}
	same, err := s.ops.SharesSource(ctx, *referrer, userID)
	if err != nil {
		return "", err
	}
	if same {
		return trialSkipSameSource, nil
	}
	return "", nil
}

// referralTrialsLeft 是这个邀请人在 at 所在的自然月还能送几个试用（不加锁的读；注册时由调用方先拿咨询锁）。
func (s *Service) referralTrialsLeft(ctx context.Context, referrer uuid.UUID, at time.Time) (int, error) {
	from, to, err := s.siteMonth(ctx, at)
	if err != nil {
		return 0, err
	}
	ids, err := s.repo.RefereeIDsBoundIn(ctx, referrer, from, to)
	if err != nil {
		return 0, err
	}
	n, err := s.trials.TrialsAmong(ctx, ids)
	if err != nil {
		return 0, err
	}
	return max(ReferralTrialMonthlyMax-n, 0), nil
}

// RefereeTrial 是邀请页上「朋友用你的链接注册能免费试用」那一句要的数：Hours 为 0 时不显示。
type RefereeTrial struct {
	Hours int // 朋友能试用多少小时；后台没开老带新试用、或这个人还没付过费时为 0
	Left  int // 这个月还能送几位
}

// refereeTrialFor 给邀请页读：只在后台开着老带新试用、试用配好了、而且这个人付过费时给时长。
func (s *Service) refereeTrialFor(ctx context.Context, cfg settingssvc.Signup, userID uuid.UUID) (RefereeTrial, error) {
	if !cfg.TrialReferralOnly || cfg.TrialHours <= 0 || cfg.TrialPlanID == nil || s.orders == nil || s.trials == nil {
		return RefereeTrial{}, nil
	}
	paid, err := s.orders.HasPaidOrder(ctx, userID)
	if err != nil || !paid {
		return RefereeTrial{}, err
	}
	left, err := s.referralTrialsLeft(ctx, userID, s.now())
	if err != nil {
		return RefereeTrial{}, err
	}
	return RefereeTrial{Hours: cfg.TrialHours, Left: left}, nil
}

// siteMonth 是 at 在站点时区所在自然月的 [1 日零点, 下月 1 日零点)。
func (s *Service) siteMonth(ctx context.Context, at time.Time) (time.Time, time.Time, error) {
	site, err := s.settings.Site(ctx)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	loc, err := time.LoadLocation(site.Timezone)
	if err != nil {
		return time.Time{}, time.Time{}, errs.Wrap(errs.Internal, err)
	}
	t := at.In(loc)
	from := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
	return from, from.AddDate(0, 1, 0), nil
}
