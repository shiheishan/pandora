package repo

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// DiscountQuotaUse 是 order_discount_quota_uses 的一行：一张单从一笔折扣额度用了多少原价（00266）。
type DiscountQuotaUse struct {
	OrderID        uuid.UUID       `gorm:"column:order_id;type:uuid;primaryKey"`
	QuotaID        uuid.UUID       `gorm:"column:quota_id;type:uuid;primaryKey"`
	DiscountBP     int             `gorm:"column:discount_bp"`
	ListAmount     decimal.Decimal `gorm:"column:list_amount"`
	ReturnedAmount decimal.Decimal `gorm:"column:returned_amount"`
}

// TableName 固定表名。
func (DiscountQuotaUse) TableName() string { return "order_discount_quota_uses" }

// QuotaUsage 是一笔额度的用量：Used 是还算数的原价（待付、已付、已开通的单，减去销毁时还回的），Orders 是用到它的单数。
type QuotaUsage struct {
	QuotaID uuid.UUID       `gorm:"column:quota_id"`
	Used    decimal.Decimal `gorm:"column:used"`
	Orders  int             `gorm:"column:orders"`
}

// QuotaUsages 合计这几笔额度的用量（一条语句，走 order_discount_quota_uses_quota_idx）；没用过的不在结果里。
// 付款超时、取消的单不算：分站单待付时先占着，关单就放回。
func (r *Repo) QuotaUsages(ctx context.Context, quotaIDs []uuid.UUID) ([]QuotaUsage, error) {
	if len(quotaIDs) == 0 {
		return nil, nil
	}
	var out []QuotaUsage
	err := r.d.Conn(ctx).Raw(`
		SELECT u.quota_id, sum(u.list_amount - u.returned_amount) AS used,
		       count(*) FILTER (WHERE u.list_amount > u.returned_amount) AS orders
		  FROM order_discount_quota_uses u
		  JOIN orders o ON o.id = u.order_id
		 WHERE u.quota_id = ANY(CAST(? AS uuid[])) AND o.status IN ('pending_payment', 'paid', 'fulfilled')
		 GROUP BY u.quota_id`, uuidArray(quotaIDs)).Scan(&out).Error
	return out, mapErr(err)
}

// InsertQuotaUses 记一张单的额度用量（建单同一事务）。
func (r *Repo) InsertQuotaUses(ctx context.Context, rows []DiscountQuotaUse) error {
	if len(rows) == 0 {
		return nil
	}
	for _, u := range rows {
		if err := checkMoney(u.ListAmount, u.ReturnedAmount); err != nil {
			return err
		}
	}
	return mapErr(r.d.Conn(ctx).Create(&rows).Error)
}

// QuotaUsesByOrders 读这几张单的额度用量，加 FOR UPDATE（销毁归还时与别的归还串行）。
func (r *Repo) QuotaUsesByOrders(ctx context.Context, orderIDs []uuid.UUID) ([]DiscountQuotaUse, error) {
	if len(orderIDs) == 0 {
		return nil, nil
	}
	var out []DiscountQuotaUse
	err := r.d.Conn(ctx).Raw(`
		SELECT order_id, quota_id, discount_bp, list_amount, returned_amount
		  FROM order_discount_quota_uses WHERE order_id = ANY(CAST(? AS uuid[])) ORDER BY order_id, quota_id FOR UPDATE`, uuidArray(orderIDs)).Scan(&out).Error
	return out, mapErr(err)
}

// ReturnQuotaUse 把一行用量的已还原价设成 amount；只改还没还过的行（带旧值条件），返回改没改到。
func (r *Repo) ReturnQuotaUse(ctx context.Context, orderID, quotaID uuid.UUID, amount decimal.Decimal) (bool, error) {
	if err := checkMoney(amount); err != nil {
		return false, err
	}
	res := r.d.Conn(ctx).Exec(`
		UPDATE order_discount_quota_uses SET returned_amount = ?
		 WHERE order_id = ? AND quota_id = ? AND returned_amount = 0`, amount, orderID, quotaID)
	return res.RowsAffected == 1, mapErr(res.Error)
}
