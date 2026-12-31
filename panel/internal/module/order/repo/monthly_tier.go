package repo

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ResellerListAmount 是 order_reseller_list_amounts 的一行：一张分销单、分站单的原价，与其中按每月阶梯算的部分（00267）。
type ResellerListAmount struct {
	OrderID        uuid.UUID       `gorm:"column:order_id;type:uuid;primaryKey"`
	UserID         uuid.UUID       `gorm:"column:user_id;type:uuid"`
	ListAmount     decimal.Decimal `gorm:"column:list_amount"`
	TierAmount     decimal.Decimal `gorm:"column:tier_amount"`
	TierBP         *int            `gorm:"column:tier_bp"`
	ReturnedAmount decimal.Decimal `gorm:"column:returned_amount"`
	CreatedAt      time.Time       `gorm:"column:created_at"`
}

// TableName 固定表名。
func (ResellerListAmount) TableName() string { return "order_reseller_list_amounts" }

// ResellerMonthAmount 是一位分销商从 since 起建的、还待付 / 已付 / 已开通的单的原价合计（减去销毁扣回的）；没有为 0。
// 走 order_reseller_list_amounts_user_idx；付款超时、取消的单不算（同 QuotaUsages）。
func (r *Repo) ResellerMonthAmount(ctx context.Context, userID uuid.UUID, since time.Time) (decimal.Decimal, error) {
	var out struct {
		Sum decimal.Decimal `gorm:"column:sum"`
	}
	err := r.d.Conn(ctx).Raw(`
		SELECT coalesce(sum(a.list_amount - a.returned_amount), 0) AS sum
		  FROM order_reseller_list_amounts a
		  JOIN orders o ON o.id = a.order_id
		 WHERE a.user_id = ? AND a.created_at >= ? AND o.status IN ('pending_payment', 'paid', 'fulfilled')`, userID, since).Scan(&out).Error
	return out.Sum, mapErr(err)
}

// InsertResellerListAmount 记一张单的原价（建单同一事务）。
func (r *Repo) InsertResellerListAmount(ctx context.Context, row ResellerListAmount) error {
	if err := checkMoney(row.ListAmount, row.TierAmount, row.ReturnedAmount); err != nil {
		return err
	}
	return mapErr(r.d.Conn(ctx).Create(&row).Error)
}

// ResellerListAmountsByOrders 读这几张单的原价行，加 FOR UPDATE（销毁扣回时与别的扣回串行）。
func (r *Repo) ResellerListAmountsByOrders(ctx context.Context, orderIDs []uuid.UUID) ([]ResellerListAmount, error) {
	if len(orderIDs) == 0 {
		return nil, nil
	}
	var out []ResellerListAmount
	err := r.d.Conn(ctx).Raw(`
		SELECT order_id, user_id, list_amount, tier_amount, tier_bp, returned_amount, created_at
		  FROM order_reseller_list_amounts WHERE order_id = ANY(CAST(? AS uuid[])) ORDER BY order_id FOR UPDATE`, uuidArray(orderIDs)).Scan(&out).Error
	return out, mapErr(err)
}

// ReturnResellerListAmount 把一行的扣回原价设成 amount；只改还没扣回过的行（带旧值条件），返回改没改到。
func (r *Repo) ReturnResellerListAmount(ctx context.Context, orderID uuid.UUID, amount decimal.Decimal) (bool, error) {
	if err := checkMoney(amount); err != nil {
		return false, err
	}
	res := r.d.Conn(ctx).Exec(`
		UPDATE order_reseller_list_amounts SET returned_amount = ?
		 WHERE order_id = ? AND returned_amount = 0`, amount, orderID)
	return res.RowsAffected == 1, mapErr(res.Error)
}
