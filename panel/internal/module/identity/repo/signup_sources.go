package repo

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/identity/model"
)

// InsertSignupSource 插入新账号的注册来源（一人一行）。
func (r *Repo) InsertSignupSource(ctx context.Context, s *model.UserSignupSource) error {
	return mapErr(r.d.Conn(ctx).Create(s).Error)
}

// SignupSourceRow 是一个经用户端注册的账号与它的来源；没有的来源为空串。
type SignupSourceRow struct {
	UserID       uuid.UUID `gorm:"column:user_id"`
	CreatedAt    time.Time `gorm:"column:created_at"`
	ReferrerHost string    `gorm:"column:referrer_host"`
	Channel      string    `gorm:"column:channel"`
	InviteCode   string    `gorm:"column:invite_code"`
}

// SignupSources 一条 SQL 取注册时刻落在 [from, to) 的账号与来源（走 user_signup_sources_created_idx）。
func (r *Repo) SignupSources(ctx context.Context, from, to time.Time) ([]SignupSourceRow, error) {
	var out []SignupSourceRow
	err := r.d.Conn(ctx).Raw(`
		SELECT user_id, created_at, coalesce(referrer_host, '') AS referrer_host,
		       coalesce(channel, '') AS channel, coalesce(invite_code, '') AS invite_code
		  FROM user_signup_sources
		 WHERE created_at >= ? AND created_at < ?
		 ORDER BY created_at, user_id`, from, to).Scan(&out).Error
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

// InviteVisitRow 是一个邀请码在一段日子里的打开次数。
type InviteVisitRow struct {
	Code   string `gorm:"column:code"`
	Visits int64  `gorm:"column:visits"`
}

// InviteVisitsByCode 一条 SQL 按邀请码汇总日子在 [fromDay, toDay) 的打开次数（日子是站点时区的 YYYY-MM-DD）。
func (r *Repo) InviteVisitsByCode(ctx context.Context, fromDay, toDay string) ([]InviteVisitRow, error) {
	var out []InviteVisitRow
	err := r.d.Conn(ctx).Raw(`
		SELECT upper(c.code::text) AS code, sum(d.visits) AS visits
		  FROM invite_visit_days d JOIN invite_codes c ON c.id = d.invite_code_id
		 WHERE d.day >= ?::date AND d.day < ?::date
		 GROUP BY 1`, fromDay, toDay).Scan(&out).Error
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

// LastLoginRow 是一个用户最近一次登录的时刻。
type LastLoginRow struct {
	ID          uuid.UUID `gorm:"column:id"`
	LastLoginAt time.Time `gorm:"column:last_login_at"`
}

// LastLogins 批量取用户最近一次登录；没登录过的不在结果里。ids 为空不查库。
func (r *Repo) LastLogins(ctx context.Context, ids []uuid.UUID) ([]LastLoginRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var out []LastLoginRow
	err := r.d.Conn(ctx).Raw(
		`SELECT id, last_login_at FROM users WHERE id IN ? AND last_login_at IS NOT NULL`, ids).Scan(&out).Error
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}
