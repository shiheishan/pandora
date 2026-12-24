package service

import (
	"context"
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 按来源看的分组维度。
const (
	SourceByChannel  = "channel"  // 链接上的渠道标记
	SourceByReferrer = "referrer" // 来路网站
	SourceByInvite   = "invite"   // 链接上的邀请码
)

// sourceTopRows 是按来源最多单列几行，其余并进「其它」。
const sourceTopRows = 20

// signupRevenueDays 是「注册后多少天内付的钱」。
const signupRevenueDays = 30

// SourceRow 是一个来源的注册与付费。Key 为空是没有这一项的（直接访问、没带标记、没带邀请码）；Other 为真是排在前面之外的合并。
type SourceRow struct {
	Key        string
	Other      bool
	Signups    int64           // 注册人数
	Paid       int64           // 其中付过钱的人数（注册后第一笔付费，到此刻为止）
	Revenue30d decimal.Decimal // 注册后 30 天内付的钱
	Visits     int64           // 只按邀请码看时有：窗口里这个码的链接被打开的次数
}

// SourceReport 是近 Days 天（站点时区，含今天）注册的账号按来源的拆分。
type SourceReport struct {
	Days     int
	By       string
	Rows     []SourceRow // 注册人数从多到少，「其它」排最后
	Total    SourceRow
	Maturing int64 // 注册还不满 30 天的人数：他们的「30 天内付的钱」还在累计
}

// SignupSources 汇总近 days 天经用户端注册的账号按来源的注册人数、付费人数与注册后 30 天内付的钱。
func (s *Service) SignupSources(ctx context.Context, days int, by string) (SourceReport, error) {
	if days == 0 {
		days = 30
	}
	if days != 7 && days != 30 && days != 90 {
		return SourceReport{}, errs.Invalid(map[string]string{"days": "只支持 7、30、90"})
	}
	if by == "" {
		by = SourceByChannel
	}
	if by != SourceByChannel && by != SourceByReferrer && by != SourceByInvite {
		return SourceReport{}, errs.Invalid(map[string]string{"by": "只支持 channel、referrer、invite"})
	}
	return cached(ctx, s, "report:v1:sources:"+strconv.Itoa(days)+":"+by, func(ctx context.Context) (SourceReport, error) {
		return s.loadSignupSources(ctx, days, by)
	})
}

func (s *Service) loadSignupSources(ctx context.Context, days int, by string) (SourceReport, error) {
	loc, err := s.location(ctx)
	if err != nil {
		return SourceReport{}, err
	}
	now := s.now()
	from := addDays(midnight(now, loc), -(days - 1))
	signups, err := s.deps.Users.SignupsWithSource(ctx, from, now.Add(time.Second))
	if err != nil {
		return SourceReport{}, err
	}
	signupAt := make(map[uuid.UUID]time.Time, len(signups))
	ids := make([]uuid.UUID, len(signups))
	for i, u := range signups {
		signupAt[u.UserID] = u.At
		ids[i] = u.UserID
	}
	paid := make(map[uuid.UUID]decimal.Decimal, len(signups))
	for start := 0; start < len(ids); start += ownerChunk {
		chunk := make(map[uuid.UUID]time.Time, ownerChunk)
		for _, id := range ids[start:min(start+ownerChunk, len(ids))] {
			chunk[id] = signupAt[id]
		}
		got, err := s.deps.Orders.SignupPaidByUsers(ctx, chunk)
		if err != nil {
			return SourceReport{}, err
		}
		for id, p := range got {
			paid[id] = p.Paid30d
		}
	}

	rows := map[string]*SourceRow{}
	row := func(key string) *SourceRow {
		r, ok := rows[key]
		if !ok {
			r = &SourceRow{Key: key, Revenue30d: decimal.Zero}
			rows[key] = r
		}
		return r
	}
	out := SourceReport{Days: days, By: by, Total: SourceRow{Revenue30d: decimal.Zero}}
	for _, u := range signups {
		key := u.Channel
		switch by {
		case SourceByReferrer:
			key = u.ReferrerHost
		case SourceByInvite:
			key = u.InviteCode
		}
		r := row(key)
		r.Signups++
		out.Total.Signups++
		if amount, ok := paid[u.UserID]; ok {
			r.Paid++
			r.Revenue30d = r.Revenue30d.Add(amount)
			out.Total.Paid++
			out.Total.Revenue30d = out.Total.Revenue30d.Add(amount)
		}
		if u.At.After(now.AddDate(0, 0, -signupRevenueDays)) {
			out.Maturing++
		}
	}
	if by == SourceByInvite {
		visits, err := s.deps.Users.InviteVisitsByCode(ctx, from.Format(time.DateOnly), addDays(midnight(now, loc), 1).Format(time.DateOnly))
		if err != nil {
			return SourceReport{}, err
		}
		for code, n := range visits {
			row(code).Visits += n
			out.Total.Visits += n
		}
	}

	list := make([]SourceRow, 0, len(rows))
	for _, r := range rows {
		list = append(list, *r)
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Signups != b.Signups {
			return a.Signups > b.Signups
		}
		if a.Visits != b.Visits {
			return a.Visits > b.Visits
		}
		return a.Key < b.Key
	})
	if len(list) > sourceTopRows {
		other := SourceRow{Other: true, Revenue30d: decimal.Zero}
		for _, r := range list[sourceTopRows:] {
			other.Signups += r.Signups
			other.Paid += r.Paid
			other.Revenue30d = other.Revenue30d.Add(r.Revenue30d)
			other.Visits += r.Visits
		}
		list = append(list[:sourceTopRows], other)
	}
	out.Rows = list
	return out, nil
}

// 续费批次的口径（与 12-24 手工取数一致）。
const (
	renewalWeeks       = 12                  // 看最近几周的到期批次（含本周）
	renewalGraceAfter  = 14 * 24 * time.Hour // 到期后多久内续上算续了，也是观察期
	renewalNewBuyAhead = 7 * 24 * time.Hour  // 到期前多久起同一个人新买一份算续了
)

// RenewalBatch 是到期日落在同一周（站点时区，周一起）的订阅期。
type RenewalBatch struct {
	WeekStart string // 那周周一，YYYY-MM-DD
	Periods   int64  // 期数
	Renewed   int64  // 其中续了的
	Observing bool   // 这周最后一天到期的还不满 14 天：续费率还会涨
}

// RenewalCohorts 是最近 12 周的到期批次，从早到晚。
type RenewalCohorts struct {
	Batches []RenewalBatch
}

// RenewalCohorts 按到期日所在的周分批算续费率。一期 = 零售、有到期日的订阅到期一次（不含后台终止的）；
// 只算主人到过本面板的：这份订阅是在本面板买的，或主人在本面板开始用的那天（站点时区零点）之后登录过；
// 续了 = 同一份订阅在到期后 14 天内续费（含提前续），或同一个人在到期前 7 天到到期后 14 天内新买了一份。
func (s *Service) RenewalCohorts(ctx context.Context) (RenewalCohorts, error) {
	return cached(ctx, s, "report:v1:renewal_cohorts", s.loadRenewalCohorts)
}

func (s *Service) loadRenewalCohorts(ctx context.Context) (RenewalCohorts, error) {
	loc, err := s.location(ctx)
	if err != nil {
		return RenewalCohorts{}, err
	}
	now := s.now()
	today := midnight(now, loc)
	thisWeek := addDays(today, -((int(today.Weekday()) + 6) % 7))
	from := addDays(thisWeek, -7*(renewalWeeks-1))
	periods, err := s.deps.Subscriptions.RenewalPeriods(ctx, from, now)
	if err != nil {
		return RenewalCohorts{}, err
	}
	firstSub, err := s.deps.Subscriptions.FirstSubscriptionAt(ctx)
	if err != nil {
		return RenewalCohorts{}, err
	}
	seen := map[uuid.UUID]struct{}{}
	var owners []uuid.UUID
	for _, p := range periods {
		if _, ok := seen[p.UserID]; !ok {
			seen[p.UserID] = struct{}{}
			owners = append(owners, p.UserID)
		}
	}
	logins, err := byChunks(ctx, owners, s.deps.Users.LastLogins)
	if err != nil {
		return RenewalCohorts{}, err
	}
	newBuys, err := byChunks(ctx, owners, func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]time.Time, error) {
		return s.deps.Orders.FulfilledNewOrderTimes(ctx, ids, from.Add(-renewalNewBuyAhead), now.Add(time.Second))
	})
	if err != nil {
		return RenewalCohorts{}, err
	}

	out := RenewalCohorts{Batches: make([]RenewalBatch, renewalWeeks)}
	for i := range out.Batches {
		start := addDays(from, 7*i)
		out.Batches[i] = RenewalBatch{
			WeekStart: start.Format(time.DateOnly),
			// 这周最后一刻到期的那期，满 14 天之前都算观察中
			Observing: now.Before(addDays(start, 7).Add(renewalGraceAfter)),
		}
	}
	for _, p := range periods {
		if !p.HasOrder {
			login, ok := logins[p.UserID]
			if !ok || firstSub == nil || login.Before(midnight(*firstSub, loc)) {
				continue
			}
		}
		day := midnight(p.PeriodEnd, loc)
		if day.Before(from) {
			continue
		}
		i := int(math.Round(day.Sub(from).Hours()/24)) / 7
		if i >= renewalWeeks {
			continue
		}
		b := &out.Batches[i]
		b.Periods++
		if renewedPeriod(p.PeriodEnd, p.RenewedAt, newBuys[p.UserID]) {
			b.Renewed++
		}
	}
	return out, nil
}

// renewedPeriod 判一期续没续：同一份订阅在到期后 14 天内续上（提前续也算），或同一个人在 [到期 − 7 天, 到期 + 14 天] 新买了一份（两端都含）。
func renewedPeriod(end time.Time, renewedAt *time.Time, newBuys []time.Time) bool {
	if renewedAt != nil && !renewedAt.After(end.Add(renewalGraceAfter)) {
		return true
	}
	for _, t := range newBuys {
		if !t.Before(end.Add(-renewalNewBuyAhead)) && !t.After(end.Add(renewalGraceAfter)) {
			return true
		}
	}
	return false
}
