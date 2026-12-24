package repo

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// SignupPaidRow 是一个新注册账号注册后付过钱：注册后 30 天内的实付合计。
type SignupPaidRow struct {
	UserID  uuid.UUID       `gorm:"column:user_id"`
	Paid30d decimal.Decimal `gorm:"column:paid_30d"`
}

// signupPaidCond 是「付了钱」的订单：零售渠道、已付或已履约、实付大于 0，充值以外的种类（充值进余额，买东西时才算花了，
// 实付本来就含余额支付的部分，再算充值就重复了）。
const signupPaidCond = `o.channel = 'retail' AND o.status IN ('paid', 'fulfilled') AND o.kind <> 'topup' AND o.paid_amount > 0`

// SignupPaid 一条 SQL 取在注册时刻 since[i] 之后付过钱的账号与 30 天内的实付合计；没付过的不在结果里。
// userIDs 与 since 一一对应；为空不查库。
func (r *Repo) SignupPaid(ctx context.Context, userIDs []uuid.UUID, since []time.Time) ([]SignupPaidRow, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	ids := make([]string, len(userIDs))
	ats := make([]string, len(since))
	for i := range userIDs {
		ids[i] = userIDs[i].String()
		ats[i] = `"` + since[i].UTC().Format(time.RFC3339Nano) + `"`
	}
	var out []SignupPaidRow
	err := r.d.Conn(ctx).Raw(`
		WITH u AS (SELECT * FROM unnest(CAST(? AS uuid[]), CAST(? AS timestamptz[])) AS u(user_id, since))
		SELECT u.user_id,
		       coalesce(sum(o.paid_amount) FILTER (WHERE o.paid_at < u.since + interval '30 days'), 0) AS paid_30d
		  FROM u JOIN orders o ON o.user_id = u.user_id AND o.paid_at >= u.since
		 WHERE `+signupPaidCond+`
		 GROUP BY u.user_id`,
		"{"+strings.Join(ids, ",")+"}", "{"+strings.Join(ats, ",")+"}").Scan(&out).Error
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

// NewOrderRow 是一张已履约新购单的主人与履约时刻。
type NewOrderRow struct {
	UserID      uuid.UUID `gorm:"column:user_id"`
	FulfilledAt time.Time `gorm:"column:fulfilled_at"`
}

// FulfilledNewOrders 一条 SQL 取这些用户履约时刻落在 [from, to) 的新购单（不分渠道，与续费率手工取数同口径）；ids 为空不查库。
func (r *Repo) FulfilledNewOrders(ctx context.Context, ids []uuid.UUID, from, to time.Time) ([]NewOrderRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var out []NewOrderRow
	err := r.d.Conn(ctx).Raw(`
		SELECT user_id, fulfilled_at
		  FROM orders
		 WHERE user_id IN ? AND kind = 'new' AND status = 'fulfilled' AND fulfilled_at >= ? AND fulfilled_at < ?`,
		ids, from, to).Scan(&out).Error
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}
