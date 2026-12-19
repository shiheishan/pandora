package repo

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// GiftCardRow 读 owner 名下本店管理码兑换出的那份分销订阅：与分销列表同一套列（当前有效凭据密文、本期流量里最紧的一行）。没有回 ok=false。
func (r *Repo) GiftCardRow(ctx context.Context, id, owner uuid.UUID, now time.Time) (ResellerRow, bool, error) {
	wNow, wGrace := trafficQuotaWindow(now)
	var out []ResellerRow
	err := r.d.Conn(ctx).Raw(`
		SELECT s.id, s.label, s.plan_id, s.status, s.current_period_end AS period_end, s.permanent, s.renewal_closed_at,
		       s.activation_pending, s.paused_by, s.created_at, sc.token_encrypted, sc.last_fetched_at,
		       q.limit_value AS traffic_limit, q.bonus_value AS traffic_bonus, q.consumed AS traffic_used
		  FROM subscriptions s
		  LEFT JOIN subscription_credentials sc ON sc.subscription_id = s.id AND sc.status = 'active'
		  LEFT JOIN LATERAL (
			SELECT qb.limit_value, qb.bonus_value, qb.consumed
			  FROM quota_balances qb
			 WHERE qb.subscription_id = s.id AND `+trafficQuotaWindowCond+`
			 ORDER BY (qb.limit_value IS NULL), (qb.limit_value + qb.bonus_value - qb.consumed), qb.period_end DESC NULLS LAST
			 LIMIT 1
		  ) q ON true
		 WHERE s.id = ? AND s.user_id = ? AND s.reseller AND NOT s.gift_card`, wNow, wGrace, id, owner).Scan(&out).Error
	if err != nil {
		return ResellerRow{}, false, mapErr(err)
	}
	if len(out) == 0 {
		return ResellerRow{}, false, nil
	}
	return out[0], true, nil
}
