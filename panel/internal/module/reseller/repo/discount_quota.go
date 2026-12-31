package repo

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/aegispanel/aegis/internal/module/reseller/model"
	"github.com/aegispanel/aegis/internal/pkg/money"
)

// DiscountQuotaListMax 是一位分销商的额度列表最多列几笔（新的在前）。
const DiscountQuotaListMax = 50

// InsertDiscountQuota 记一笔新发的折扣额度。
func (r *Repo) InsertDiscountQuota(ctx context.Context, q *model.DiscountQuota) error {
	if err := money.Check(q.Amount); err != nil {
		return err
	}
	return mapErr(r.d.Conn(ctx).Create(q).Error)
}

// ActiveDiscountQuotas 是这位分销商在 now 生效中的额度（没停用、没过期），按到期先后排（同时到期的先发的在前）：先用快过期的。
// 用没用完由 order 按用量算。走 reseller_discount_quotas_owner_idx。
func (r *Repo) ActiveDiscountQuotas(ctx context.Context, resellerID uuid.UUID, now time.Time) ([]model.DiscountQuota, error) {
	var out []model.DiscountQuota
	err := r.d.Conn(ctx).
		Where("reseller_id = ? AND revoked_at IS NULL AND expires_at > ?", resellerID, now).
		Order("expires_at, created_at, id").Find(&out).Error
	return out, mapErr(err)
}

// DiscountQuotas 列这位分销商的额度（含停用与过期的），新的在前，最多 DiscountQuotaListMax 笔。
func (r *Repo) DiscountQuotas(ctx context.Context, resellerID uuid.UUID) ([]model.DiscountQuota, error) {
	var out []model.DiscountQuota
	err := r.d.Conn(ctx).Where("reseller_id = ?", resellerID).
		Order("created_at DESC, id DESC").Limit(DiscountQuotaListMax).Find(&out).Error
	return out, mapErr(err)
}

// DiscountQuota 读这位分销商名下的一笔额度；不是他的或没有返回 false。
func (r *Repo) DiscountQuota(ctx context.Context, resellerID, id uuid.UUID) (model.DiscountQuota, bool, error) {
	var q model.DiscountQuota
	err := r.d.Conn(ctx).Where("id = ? AND reseller_id = ?", id, resellerID).Take(&q).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.DiscountQuota{}, false, nil
	}
	if err != nil {
		return model.DiscountQuota{}, false, mapErr(err)
	}
	return q, true, nil
}

// RevokeDiscountQuota 停用一笔还在生效的额度（带旧值条件：没停用过、在 now 还没过期），返回改没改到。
func (r *Repo) RevokeDiscountQuota(ctx context.Context, resellerID, id, by uuid.UUID, now time.Time) (bool, error) {
	res := r.d.Conn(ctx).Exec(`
		UPDATE reseller_discount_quotas SET revoked_at = ?, revoked_by = ?
		 WHERE id = ? AND reseller_id = ? AND revoked_at IS NULL AND expires_at > ?`, now, by, id, resellerID, now)
	return res.RowsAffected == 1, mapErr(res.Error)
}
