package service

import (
	"context"
	"encoding/hex"
	"time"

	"github.com/google/uuid"
)

// BlockedToken 是防御中心名单拦下一次带令牌的拉取后，用来写「拦截报告」的那份订阅的事实（2026-11-13 用户「按方案做」）。
// 只回令牌真的能用（凭据有效或在宽限内、订阅生效或过期可救回）的；不含令牌与链接。
type BlockedToken struct {
	UserID    uuid.UUID
	PlanName  string
	Expired   bool
	PeriodEnd time.Time
	Permanent bool
	// Unlimited 为真时 RemainingBytes 无意义
	Unlimited      bool
	RemainingBytes int64
}

// BlockedTokenOwner 按令牌哈希（sha256 的十六进制，与防御中心的 TokenHash 同口径）找回那份订阅；
// 令牌不存在、已失效、订阅已停用都回 false。只读一行（与拉取同一条 SQL），不写拉取日志。
func (s *Service) BlockedTokenOwner(ctx context.Context, hashHex string) (BlockedToken, bool, error) {
	sum, err := hex.DecodeString(hashHex)
	if err != nil || len(sum) != 32 {
		return BlockedToken{}, false, nil
	}
	now := s.clock()
	row, found, err := s.repo.PullByTokenHash(ctx, sum, now)
	if err != nil || !found {
		return BlockedToken{}, false, subErr(err)
	}
	v := verdictOf(row.CredentialStatus, row.GraceUntil, StateAt(row.Status, row.PeriodEnd, row.RenewalClosedAt, row.ActivationPending, now), now)
	if v == pullDenied {
		return BlockedToken{}, false, nil
	}
	out := BlockedToken{
		UserID: row.UserID, PlanName: s.planNames.get(ctx, s.catalog, row.PlanID, now),
		Expired: v == pullExpired, PeriodEnd: row.PeriodEnd, Permanent: row.Permanent, Unlimited: row.TrafficLimit == nil,
	}
	if row.TrafficLimit != nil {
		out.RemainingBytes = *row.TrafficLimit
		if row.TrafficBonus != nil {
			out.RemainingBytes += *row.TrafficBonus
		}
		if row.TrafficConsumed != nil {
			out.RemainingBytes -= *row.TrafficConsumed
		}
		if out.RemainingBytes < 0 {
			out.RemainingBytes = 0
		}
	}
	return out, true, nil
}
