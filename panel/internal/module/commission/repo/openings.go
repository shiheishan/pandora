package repo

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/aegispanel/aegis/internal/module/commission/model"
)

// InsertOpening 插入一行期初佣金记录；同一人同一来源已有时回 ErrDuplicate。
func (r *Repo) InsertOpening(ctx context.Context, o *model.Opening) error {
	if err := checkMoney(o.Amount); err != nil {
		return err
	}
	if err := r.d.Conn(ctx).Create(o).Error; err != nil {
		return mapErr(err)
	}
	return nil
}

// OpeningExists 报告这个人是否已迁入过这个来源的期初佣金。
func (r *Repo) OpeningExists(ctx context.Context, userID uuid.UUID, source string) (bool, error) {
	var n int64
	err := r.d.Conn(ctx).Raw(
		`SELECT count(*) FROM commission_openings WHERE user_id = ? AND source = ?`, userID, source,
	).Scan(&n).Error
	return n > 0, mapErr(err)
}

// OpeningTotalOf 用户迁入的期初可提现佣金合计（没有为 0）。
func (r *Repo) OpeningTotalOf(ctx context.Context, userID uuid.UUID) (decimal.Decimal, error) {
	var total decimal.Decimal
	err := r.d.Conn(ctx).Raw(
		`SELECT COALESCE(sum(amount), 0) FROM commission_openings WHERE user_id = ?`, userID,
	).Scan(&total).Error
	return total, mapErr(err)
}
