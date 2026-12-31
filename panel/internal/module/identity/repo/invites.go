package repo

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/identity/model"
)

// inviteUsableSQL 邀请码仍可用的条件（Find/Lock/Consume 共用）。
const inviteUsableSQL = "status = 'active' AND (expires_at IS NULL OR expires_at > now()) AND (max_uses IS NULL OR used_count < max_uses)"

// FindUsableInvite 按码查找仍可用的邀请码。
func (r *Repo) FindUsableInvite(ctx context.Context, code string) (model.InviteCode, bool, error) {
	var inv model.InviteCode
	err := r.d.Conn(ctx).Raw(
		"SELECT * FROM invite_codes WHERE code = ? AND "+inviteUsableSQL, code,
	).Scan(&inv).Error
	if err != nil {
		return model.InviteCode{}, false, err
	}
	if inv.ID == uuid.Nil {
		return model.InviteCode{}, false, nil
	}
	return inv, true, nil
}

// LockUsableInvite 锁定仍可用的邀请码行。
func (r *Repo) LockUsableInvite(ctx context.Context, id uuid.UUID) (model.InviteCode, bool, error) {
	var inv model.InviteCode
	err := r.d.Conn(ctx).Raw(
		"SELECT * FROM invite_codes WHERE id = ? AND "+inviteUsableSQL+" FOR UPDATE", id,
	).Scan(&inv).Error
	if err != nil {
		return model.InviteCode{}, false, err
	}
	if inv.ID == uuid.Nil {
		return model.InviteCode{}, false, nil
	}
	return inv, true, nil
}

// ConsumeInvite 在仍可用时增加使用次数并可能置为 exhausted。singleUse 为 true 时这次用完就置 exhausted（对应设置「邀请码永不失效」关闭时的个人码）。
func (r *Repo) ConsumeInvite(ctx context.Context, id uuid.UUID, singleUse bool) (bool, error) {
	sql := `UPDATE invite_codes SET used_count = used_count + 1,
	  status = CASE WHEN ? OR (max_uses IS NOT NULL AND used_count + 1 >= max_uses) THEN 'exhausted' ELSE status END
	  WHERE id = ? AND ` + inviteUsableSQL
	res := r.d.Conn(ctx).Exec(sql, singleUse, id)
	if res.Error != nil {
		return false, mapErr(res.Error)
	}
	return res.RowsAffected == 1, nil
}

// InsertReferral 插入邀请关系。
func (r *Repo) InsertReferral(ctx context.Context, ref *model.Referral) error {
	return mapErr(r.d.Conn(ctx).Create(ref).Error)
}

// ActiveInviteOf 查用户当前 active 的个人邀请码。
func (r *Repo) ActiveInviteOf(ctx context.Context, ownerID uuid.UUID) (model.InviteCode, bool, error) {
	var inv model.InviteCode
	err := r.d.Conn(ctx).Raw(
		"SELECT * FROM invite_codes WHERE owner_user_id = ? AND status = 'active' ORDER BY created_at LIMIT 1",
		ownerID,
	).Scan(&inv).Error
	if err != nil {
		return model.InviteCode{}, false, err
	}
	if inv.ID == uuid.Nil {
		return model.InviteCode{}, false, nil
	}
	return inv, true, nil
}

// OwnerInvites 列出某人的个人邀请码：active 在前，再按创建时间倒序，最多 limit 个。
func (r *Repo) OwnerInvites(ctx context.Context, ownerID uuid.UUID, limit int) ([]model.InviteCode, error) {
	var list []model.InviteCode
	err := r.d.Conn(ctx).Raw(
		"SELECT * FROM invite_codes WHERE owner_user_id = ? ORDER BY (status = 'active') DESC, created_at DESC, id DESC LIMIT ?",
		ownerID, limit,
	).Scan(&list).Error
	if err != nil {
		return nil, err
	}
	if list == nil {
		return []model.InviteCode{}, nil
	}
	return list, nil
}

// CountActiveOwnerInvites 统计某人当前 active 的个人邀请码个数（调用方已锁用户行）。
func (r *Repo) CountActiveOwnerInvites(ctx context.Context, ownerID uuid.UUID) (int64, error) {
	var n int64
	err := r.d.Conn(ctx).Raw(
		"SELECT count(*) FROM invite_codes WHERE owner_user_id = ? AND status = 'active'",
		ownerID,
	).Scan(&n).Error
	return n, err
}

// IncInviteVisit 给一个 active 的邀请码访问量加一，同一条语句里给这个码在 day（站点时区的 YYYY-MM-DD）的打开次数加一；
// 码不存在或不是 active 时什么都不做（不算错）。
func (r *Repo) IncInviteVisit(ctx context.Context, code, day string) error {
	return r.d.Conn(ctx).Exec(`
		WITH c AS (
		  UPDATE invite_codes SET visit_count = visit_count + 1 WHERE code = ? AND status = 'active' RETURNING id
		)
		INSERT INTO invite_visit_days (invite_code_id, day, visits) SELECT id, ?::date, 1 FROM c
		ON CONFLICT (invite_code_id, day) DO UPDATE SET visits = invite_visit_days.visits + 1`,
		code, day,
	).Error
}

// InsertOwnerInvite 新建一个个人邀请码；码撞了（唯一约束）不算插入，调用方换一个码重试。
func (r *Repo) InsertOwnerInvite(ctx context.Context, ownerID uuid.UUID, code string) (model.InviteCode, bool, error) {
	var inv model.InviteCode
	res := r.d.Conn(ctx).Raw(
		"INSERT INTO invite_codes (code, owner_user_id) VALUES (?, ?) ON CONFLICT DO NOTHING RETURNING *",
		code, ownerID,
	).Scan(&inv)
	if res.Error != nil {
		return model.InviteCode{}, false, mapErr(res.Error)
	}
	return inv, inv.ID != uuid.Nil, nil
}

// InviteeRow 是我邀请来的一个人。
type InviteeRow struct {
	Email    string    `gorm:"column:email"`
	BoundAt  time.Time `gorm:"column:bound_at"`
	RiskFlag string    `gorm:"column:risk_flag"`
}

// Invitees 列出我邀请的用户。
func (r *Repo) Invitees(ctx context.Context, referrerID uuid.UUID, limit int) ([]InviteeRow, error) {
	var rows []InviteeRow
	err := r.d.Conn(ctx).Raw(
		`SELECT u.email::text AS email, r.bound_at, r.risk_flag FROM effective_referrals r JOIN users u ON u.id = r.referee_user_id
		 WHERE r.referrer_user_id = ? ORDER BY r.bound_at DESC LIMIT ?`,
		referrerID, limit,
	).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return []InviteeRow{}, nil
	}
	return rows, nil
}

// LockReferralTrials 拿「这个邀请人本月送试用」的事务级咨询锁：同一邀请人的几笔注册并发时逐个数名额，不会一起超过上限。
func (r *Repo) LockReferralTrials(ctx context.Context, referrerID uuid.UUID) error {
	return r.d.Conn(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended('identity:referral_trial:' || ?::text, 0))", referrerID).Error
}

// RefereeIDsBoundIn 是这个邀请人在 [from, to) 里绑定的被邀请人（referrals_referrer_idx）。
func (r *Repo) RefereeIDsBoundIn(ctx context.Context, referrerID uuid.UUID, from, to time.Time) ([]uuid.UUID, error) {
	ids := []uuid.UUID{}
	err := r.d.Conn(ctx).Model(&model.Referral{}).
		Where("referrer_user_id = ? AND bound_at >= ? AND bound_at < ?", referrerID, from, to).Pluck("referee_user_id", &ids).Error
	return ids, mapErr(err)
}

// ReferralBoundAt 是这个被邀请人的邀请关系绑定时刻；没有邀请关系回 false。
func (r *Repo) ReferralBoundAt(ctx context.Context, refereeID uuid.UUID) (time.Time, bool, error) {
	var at []time.Time
	err := r.d.Conn(ctx).Model(&model.Referral{}).Where("referee_user_id = ?", refereeID).Pluck("bound_at", &at).Error
	if err != nil || len(at) == 0 {
		return time.Time{}, false, mapErr(err)
	}
	return at[0], true, nil
}
