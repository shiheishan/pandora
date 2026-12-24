package repo

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// RenewalPeriodRow 是一期到期的订阅期：哪份订阅、谁的、是不是在本面板买的、这期哪天到期、这期是什么时候续上的（没续为空）。
type RenewalPeriodRow struct {
	SubscriptionID uuid.UUID  `gorm:"column:subscription_id"`
	UserID         uuid.UUID  `gorm:"column:user_id"`
	HasOrder       bool       `gorm:"column:has_order"`
	PeriodEnd      time.Time  `gorm:"column:period_end"`
	RenewedAt      *time.Time `gorm:"column:renewed_at"`
}

// RenewalPeriods 一条 SQL 取到期时刻落在 [from, to) 的订阅期（to 由调用方截到此刻，还没到期的不算一期）。
// 口径与续费率手工取数一致：只算零售、有到期日的（不是永久、不是分销、不是礼品卡），去掉后台终止的（expired 事件带 reason）；
// 一期的到期时刻取 renewed 事件的 previous_end（这期续上了，续上的时刻是事件时刻），或还没续的订阅的 current_period_end。
func (r *Repo) RenewalPeriods(ctx context.Context, from, to time.Time) ([]RenewalPeriodRow, error) {
	var out []RenewalPeriodRow
	err := r.d.Conn(ctx).Raw(`
		WITH base AS (
		  SELECT s.id, s.user_id, s.current_period_end, s.source_order_id IS NOT NULL AS has_order
		    FROM subscriptions s
		   WHERE NOT s.permanent AND NOT s.gift_card AND NOT s.reseller
		     AND NOT EXISTS (SELECT 1 FROM subscription_events t
		                      WHERE t.subscription_id = s.id AND t.event_type = 'expired' AND t.payload->'reason' IS NOT NULL)
		), ends AS (
		  SELECT b.id AS subscription_id, b.user_id, b.has_order,
		         (e.payload->>'previous_end')::timestamptz AS period_end, e.occurred_at AS renewed_at
		    FROM subscription_events e JOIN base b ON b.id = e.subscription_id
		   WHERE e.event_type = 'renewed'
		  UNION ALL
		  SELECT b.id, b.user_id, b.has_order, b.current_period_end, NULL
		    FROM base b
		)
		SELECT * FROM ends WHERE period_end >= ? AND period_end < ?
		 ORDER BY period_end, subscription_id`, from, to).Scan(&out).Error
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

// FirstSubscriptionAt 是库里第一份订阅建立的时刻（本面板开始用的那天，迁入的订阅也算）；还没有订阅回 nil。
func (r *Repo) FirstSubscriptionAt(ctx context.Context) (*time.Time, error) {
	var at *time.Time
	if err := r.d.Conn(ctx).Raw(`SELECT min(created_at) FROM subscriptions`).Scan(&at).Error; err != nil {
		return nil, mapErr(err)
	}
	return at, nil
}
