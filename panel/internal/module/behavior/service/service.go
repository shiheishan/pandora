// Package service 是 behavior 模块的业务层：收浏览器报上来的站内行为事件，核对、归类后落进 behavior_events；
// 外加保留期清理。彻底删除用户时他的行由 identity 的库函数 purge_user_data 清（迁移 00251）。
//
// 本模块只拥有 behavior_events 一张表。它记的是用户端页面上发生的事（落地、看了哪个页面），和 report 的「行为趋势」
// （activity_daily：注册、登录、下单按天的次数，来自审计）不是一回事。下单、付款以订单表为准，不靠这里的事件。
// 记不记由降级开关 behavior.tracking 定（缺省关）；上报来自不可信的浏览器，种类与代号只收清单里的（events.go），
// 不收自由文本，不记 IP 与 UA 原文。
//
// 落库是监控类写入：不等 WAL 落盘（tx 的 DoAsyncCommit），整机断电时丢最后零点几秒的事件，换上报不排队等 fsync。
package service

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/aegispanel/aegis/internal/module/behavior/model"
	"github.com/aegispanel/aegis/internal/module/behavior/repo"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
	"github.com/aegispanel/aegis/internal/pkg/reqmeta"
	"github.com/aegispanel/aegis/internal/pkg/tx"
)

// MaxAnonymousEvents 是没登录的一次上报最多记几个事件：匿名访客只有落地与首页、登录、注册几个页面，
// 正常一批就两三个；多出来的不记，免得不要账号就能往表里灌数据。
const MaxAnonymousEvents = 5

// 写入预算：过去 24 小时全站最多写 MaxDailyRows 行，其中没登录的最多 MaxDailyAnonymousRows 行；到了就先不记，
// 窗口滑过去自己恢复。上报口不要登录、直接写库，限流按请求数算而一批能带几十个事件，光靠限流挡不住有人成心灌表。
// 预算把表的大小封了顶（预算 × 保留天数），也保证保留期任务删得完（它一天最多删 100 万行）。
// 没登录的单独一份：不要账号就能发，不让它把登录用户的份额占光。数字比一个几千用户的站点一天的量高一个数量级。
const (
	MaxDailyRows          = 100_000
	MaxDailyAnonymousRows = 30_000
	// writtenTTL 是写入量多久重数一次：中间用上一次的数，所以最多超出预算一分钟的写入
	writtenTTL = time.Minute
)

// store 是 service 用到的 repo 方法；*repo.Repo 实现它。
type store interface {
	Insert(ctx context.Context, rows []model.Event) error
	Written(ctx context.Context, since time.Time) (total, anonymous int64, err error)
	Purge(ctx context.Context, before time.Time, batch int) (int64, error)
}

var _ store = (*repo.Repo)(nil)

// txRunner 是 *tx.Manager 的事务入口；行为事件只用不等落盘的那一种。
type txRunner interface {
	DoAsyncCommit(ctx context.Context, fn func(ctx context.Context) error) error
}

var _ txRunner = (*tx.Manager)(nil)

// Switches 是总开关的读取面；*settingssvc.Service 直接满足。
type Switches interface {
	SwitchEnabled(ctx context.Context, code string) (bool, error)
}

// Users 是 behavior 要的账号读取面；*identitysvc.Service 直接满足。
type Users interface {
	// IsDeleted 报告用户是否已注销（不存在回 false），读时给用户行加共享锁并持有到事务提交。
	IsDeleted(ctx context.Context, userID uuid.UUID) (bool, error)
}

// Service 是 behavior 模块的 service。
type Service struct {
	repo     store
	tx       txRunner
	switches Switches
	users    Users
	now      func() time.Time

	// 过去 24 小时的写入量，每个进程各数各的（writtenTTL 内不重数）
	writtenMu   sync.Mutex
	writtenAt   time.Time
	writtenAll  int64
	writtenAnon int64
}

// New 构造 Service。
func New(r *repo.Repo, txm *tx.Manager, switches Switches, users Users) *Service {
	return &Service{repo: r, tx: txm, switches: switches, users: users, now: time.Now}
}

// Batch 是浏览器的一次上报：访客号与一批事件。
type Batch struct {
	// Visitor 是浏览器里随机生成的访客号（uuid 文本）
	Visitor string
	Events  []Incoming
}

// Outcome 是一次上报的结果。Recording 为假表示总开关关着：浏览器据此在这次访问里不再上报。
type Outcome struct {
	Recording bool
	Accepted  int
}

// Record 记一批事件。账号取自登录主体（没登录就是匿名访客，只记前 MaxAnonymousEvents 个），时刻按服务端的钟减去
// 浏览器报的间隔，设备类别从 UA 归。清单外的事件丢掉、其余照记。
// 总开关关着时什么都不记，照样回成功；我们自己的运维请求也不记（不是用户的行为）。
// 登录着的一批和注销、彻底删除互斥：鉴权通过以后账号被删掉的在途上报不落库，否则删干净的账号名下又会长出行。
// 写入预算用完时不记：全站的用完回 Recording 为假（浏览器这次访问不再报），只是没登录的那份用完照回成功、
// 记 0 个（这个人登录以后还要接着记）。
func (s *Service) Record(ctx context.Context, b Batch) (Outcome, error) {
	visitor, err := uuid.Parse(b.Visitor)
	if err != nil || visitor == uuid.Nil {
		return Outcome{}, errs.Invalid(map[string]string{"visitor": "访客号格式不对"})
	}
	on, err := s.switches.SwitchEnabled(ctx, settingssvc.SwitchBehaviorTracking)
	if err != nil {
		return Outcome{}, errs.Wrap(errs.Internal, err)
	}
	if !on {
		return Outcome{}, nil
	}
	meta := reqmeta.From(ctx)
	if meta.Ops {
		return Outcome{Recording: true}, nil
	}
	var userID *uuid.UUID
	limit := MaxAnonymousEvents
	if p, ok := authn.From(ctx); ok {
		userID = &p.UserID
		limit = len(b.Events)
	}
	all, anon, err := s.written(ctx)
	if err != nil {
		return Outcome{}, errs.Wrap(errs.Internal, err)
	}
	if all >= MaxDailyRows {
		return Outcome{}, nil
	}
	if userID == nil && anon >= MaxDailyAnonymousRows {
		return Outcome{Recording: true}, nil
	}
	now := s.now().UTC().Truncate(time.Microsecond)
	device := deviceOf(meta.UserAgent)
	rows := make([]model.Event, 0, min(len(b.Events), limit))
	for _, in := range b.Events {
		if len(rows) == limit {
			break
		}
		e, ok := clean(in)
		if !ok {
			continue
		}
		e.At = now.Add(-agoOf(in.AgoMs))
		e.VisitorID = visitor
		e.UserID = userID
		e.Device = device
		rows = append(rows, e)
	}
	if len(rows) == 0 {
		return Outcome{Recording: true}, nil
	}
	accepted := 0
	err = s.tx.DoAsyncCommit(ctx, func(ctx context.Context) error {
		accepted = 0
		if userID != nil {
			// 先于写入：identity 读时给用户行加共享锁，与注销、彻底删除（先锁用户行）互斥。
			// 删除提交前进来的上报先写完、随后被清掉；提交后才轮到的读到已注销，不写
			deleted, err := s.users.IsDeleted(ctx, *userID)
			if err != nil {
				return err
			}
			if deleted {
				return nil
			}
		}
		if err := s.repo.Insert(ctx, rows); err != nil {
			return err
		}
		accepted = len(rows)
		return nil
	})
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{Recording: true, Accepted: accepted}, nil
}

// written 回过去 24 小时写入的行数（全部的、其中没登录的）。writtenTTL 内用上一次数的，到点的那一个请求去数；
// 数的时候别的请求等它（一分钟一次，走索引）。数失败不记这次的结果，下一个请求再数。
func (s *Service) written(ctx context.Context) (all, anon int64, err error) {
	s.writtenMu.Lock()
	defer s.writtenMu.Unlock()
	now := s.now()
	if !s.writtenAt.IsZero() && now.Sub(s.writtenAt) < writtenTTL {
		return s.writtenAll, s.writtenAnon, nil
	}
	all, anon, err = s.repo.Written(ctx, now.Add(-24*time.Hour))
	if err != nil {
		return 0, 0, err
	}
	if all >= MaxDailyRows || anon >= MaxDailyAnonymousRows {
		plog.From(ctx).Warn("站内行为记录的写入预算用完，先不记", zap.Int64("rows_24h", all), zap.Int64("anonymous_rows_24h", anon))
	}
	s.writtenAt, s.writtenAll, s.writtenAnon = now, all, anon
	return all, anon, nil
}

// Purge 删 before 之前的事件，最多 batch 行，返回删了几行（保留期任务分批调）。
func (s *Service) Purge(ctx context.Context, before time.Time, batch int) (int64, error) {
	return s.repo.Purge(ctx, before, batch)
}
