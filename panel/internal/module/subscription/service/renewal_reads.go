package service

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// RenewalPeriod 是一期到期的订阅期（零售、有到期日、不是后台终止的）。
type RenewalPeriod struct {
	SubscriptionID uuid.UUID
	UserID         uuid.UUID
	HasOrder       bool       // 这份订阅是在本面板买的（有来源订单）；迁入的、试用、后台开的为 false
	PeriodEnd      time.Time  // 这期的到期时刻
	RenewedAt      *time.Time // 这期续上的时刻（同一份订阅续费，含提前续）；没续为 nil
}

// RenewalPeriods 给后台续费批次：到期时刻落在 [from, to) 的订阅期，to 晚于此刻时截到此刻。
func (s *Service) RenewalPeriods(ctx context.Context, from, to time.Time) ([]RenewalPeriod, error) {
	if now := s.clock(); to.After(now) {
		to = now
	}
	rows, err := s.repo.RenewalPeriods(ctx, from, to)
	if err != nil {
		return nil, subErr(err)
	}
	out := make([]RenewalPeriod, len(rows))
	for i, r := range rows {
		out[i] = RenewalPeriod{SubscriptionID: r.SubscriptionID, UserID: r.UserID, HasOrder: r.HasOrder, PeriodEnd: r.PeriodEnd, RenewedAt: r.RenewedAt}
	}
	return out, nil
}

// FirstSubscriptionAt 是库里第一份订阅建立的时刻（迁入的也算，即本面板开始用的时刻）；还没有订阅回 nil。
func (s *Service) FirstSubscriptionAt(ctx context.Context) (*time.Time, error) {
	at, err := s.repo.FirstSubscriptionAt(ctx)
	return at, subErr(err)
}
