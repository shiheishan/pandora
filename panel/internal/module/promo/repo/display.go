package repo

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/promo/model"
)

// Display 是一张券在用户端展示给哪几类人；四个都是 false = 不展示。
type Display struct {
	New, Lapsed, Monthly, Other bool
}

// SetCouponDisplay 改一张券的展示对象。调用方已在事务里锁住这一行并确认没删。
func (r *Repo) SetCouponDisplay(ctx context.Context, id uuid.UUID, d Display) error {
	return r.d.Conn(ctx).Exec(
		`UPDATE coupons SET show_new = ?, show_lapsed = ?, show_monthly = ?, show_other = ?, updated_at = now() WHERE id = ?`,
		d.New, d.Lapsed, d.Monthly, d.Other, id,
	).Error
}

// DisplayedCoupons 列出现在正在展示、此刻还能用的券（启用、没删、在有效期内、总次数没用完），
// 快到期的在前、不限期的在后，最多 limit 张。券表行数少（千级），不为它建索引。
func (r *Repo) DisplayedCoupons(ctx context.Context, now time.Time, limit int) ([]model.Coupon, error) {
	var rows []model.Coupon
	err := r.d.Conn(ctx).Raw(
		`SELECT * FROM coupons
		  WHERE (show_new OR show_lapsed OR show_monthly OR show_other)
		    AND deleted_at IS NULL AND status = 'active'
		    AND (valid_from IS NULL OR valid_from <= ?)
		    AND (valid_until IS NULL OR valid_until >= ?)
		    AND (max_redemptions IS NULL OR redeemed_count + reserved_count < max_redemptions)
		  ORDER BY valid_until NULLS LAST, created_at DESC, code
		  LIMIT ?`,
		now, now, limit,
	).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ActiveCountsByUser 一条语句数出用户在这些券上 held 或 captured 的条数（口径同 CountActiveByUser）；没有的券不在结果里。
func (r *Repo) ActiveCountsByUser(ctx context.Context, couponIDs []uuid.UUID, userID uuid.UUID) (map[uuid.UUID]int64, error) {
	out := make(map[uuid.UUID]int64, len(couponIDs))
	if len(couponIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		CouponID uuid.UUID `gorm:"column:coupon_id"`
		N        int64     `gorm:"column:n"`
	}
	err := r.d.Conn(ctx).Raw(
		`SELECT coupon_id, count(*) AS n FROM coupon_redemptions
		  WHERE coupon_id IN ? AND user_id = ? AND status IN ('held','captured')
		  GROUP BY coupon_id`,
		couponIDs, userID,
	).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.CouponID] = row.N
	}
	return out, nil
}
