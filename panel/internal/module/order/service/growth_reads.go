package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// SignupPaid 是一个新注册账号注册后付过钱：注册后 30 天内的实付合计（零售、充值以外，含余额支付的部分；30 天之后才付的为 0）。
type SignupPaid struct {
	Paid30d decimal.Decimal
}

// SignupPaidByUsers 给后台「按来源看」：每个账号在各自注册时刻（signupAt）之后付过钱的；没付过的不在结果里。
func (s *Service) SignupPaidByUsers(ctx context.Context, signupAt map[uuid.UUID]time.Time) (map[uuid.UUID]SignupPaid, error) {
	ids := make([]uuid.UUID, 0, len(signupAt))
	since := make([]time.Time, 0, len(signupAt))
	for id, at := range signupAt {
		ids = append(ids, id)
		since = append(since, at)
	}
	rows, err := s.repo.SignupPaid(ctx, ids, since)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]SignupPaid, len(rows))
	for _, r := range rows {
		out[r.UserID] = SignupPaid{Paid30d: r.Paid30d}
	}
	return out, nil
}

// FulfilledNewOrderTimes 给后台续费批次的「同一个人新买了一份」：这些用户履约时刻落在 [from, to) 的新购单时刻。
func (s *Service) FulfilledNewOrderTimes(ctx context.Context, ids []uuid.UUID, from, to time.Time) (map[uuid.UUID][]time.Time, error) {
	rows, err := s.repo.FulfilledNewOrders(ctx, ids, from, to)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID][]time.Time)
	for _, r := range rows {
		out[r.UserID] = append(out[r.UserID], r.FulfilledAt)
	}
	return out, nil
}
