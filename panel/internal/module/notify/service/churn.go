package service

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/notify/model"
	"github.com/aegispanel/aegis/internal/pkg/crypto"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 过期召回邮件里的「没续原因」（十倍路径方案 12-24 第 3 项）：过期第 surveyRecallDay 天那封带三个链接，点一下就记下，不用登录。
// 链接里的令牌是这一份、这一期（期末）的签名：只能给它记一次原因，做不了别的事（不登录、不读账号、不改订阅）。

// 没续原因：库里 CHECK 同这三个值（迁移 00247）。
const (
	ChurnCantConnect = "cant_connect" // 连不上
	ChurnNotNeeded   = "not_needed"   // 暂时用不着
	ChurnSwitched    = "switched"     // 换了别家
)

// churnReasons 是三种原因，按邮件里的顺序。
var churnReasons = []string{ChurnCantConnect, ChurnNotNeeded, ChurnSwitched}

// surveyRecallDay 是带没续原因的那一档召回（过期第几天）；要在 recallDays 里。
const surveyRecallDay = 7

// churnLinkTTL 是令牌从期末起的有效期：召回第 7 天发出，留够人回头翻邮件的时间。
const churnLinkTTL = 90 * 24 * time.Hour

// ErrChurnLinkInvalid 是令牌对不上、过期或那一份已不存在。
var ErrChurnLinkInvalid = errs.Newf(errs.NotFound, "链接无效或已过期")

const churnPayloadLen = 16 + 8
const churnSigLen = 16

func (s *Service) churnSig(payload []byte) []byte {
	return s.keys.HMAC(crypto.InfoHMACChurnReason, append([]byte("churn-reason:"), payload...))[:churnSigLen]
}

// churnToken 给这一份这一期签一个令牌（base64url，无填充）。
func (s *Service) churnToken(subID uuid.UUID, periodEnd time.Time) string {
	payload := make([]byte, churnPayloadLen)
	copy(payload, subID[:])
	binary.BigEndian.PutUint64(payload[16:], uint64(periodEnd.Unix())) //nolint:gosec // 按位存取，读回时原样转回 int64
	return base64.RawURLEncoding.EncodeToString(append(payload, s.churnSig(payload)...))
}

// parseChurnToken 验签并取出订阅与期末；签名不对、过期返回 ErrChurnLinkInvalid。
func (s *Service) parseChurnToken(token string, now time.Time) (uuid.UUID, time.Time, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != churnPayloadLen+churnSigLen {
		return uuid.Nil, time.Time{}, ErrChurnLinkInvalid
	}
	payload, sig := raw[:churnPayloadLen], raw[churnPayloadLen:]
	if !hmac.Equal(sig, s.churnSig(payload)) {
		return uuid.Nil, time.Time{}, ErrChurnLinkInvalid
	}
	subID, err := uuid.FromBytes(payload[:16])
	if err != nil {
		return uuid.Nil, time.Time{}, ErrChurnLinkInvalid
	}
	end := time.Unix(int64(binary.BigEndian.Uint64(payload[16:])), 0).UTC() //nolint:gosec // 已验签，是 churnToken 按位写进去的值
	if now.After(end.Add(churnLinkTTL)) {
		return uuid.Nil, time.Time{}, ErrChurnLinkInvalid
	}
	return subID, end, nil
}

// churnLinks 是召回邮件里三个原因的链接（变量 reason_*_url）；主域名没配时为空串。
func (s *Service) churnLinks(base string, subID uuid.UUID, periodEnd time.Time) map[string]string {
	out := make(map[string]string, len(churnReasons))
	t := s.churnToken(subID, periodEnd)
	for _, r := range churnReasons {
		v := ""
		if base != "" {
			v = base + "/#/reason?t=" + t + "&r=" + r
		}
		out["reason_"+r+"_url"] = v
	}
	return out
}

// ChurnAnswer 是记原因的结果：Reason 是这一期记下的那个（先点的为准），Recorded 表示这次新记的。
type ChurnAnswer struct {
	SubscriptionID uuid.UUID
	Reason         string
	Recorded       bool
}

// RecordChurnReason 凭召回邮件里的令牌给那一份那一期记一个没续原因；已经记过的不改，回已记的那个。
func (s *Service) RecordChurnReason(ctx context.Context, token, reason string) (ChurnAnswer, error) {
	if !validChurnReason(reason) {
		return ChurnAnswer{}, errs.Invalid(map[string]string{"reason": "原因只能是连不上、暂时用不着、换了别家之一"})
	}
	subID, end, err := s.parseChurnToken(token, s.now())
	if err != nil {
		return ChurnAnswer{}, err
	}
	if s.subs == nil {
		return ChurnAnswer{}, errs.Wrap(errs.Internal, fmt.Errorf("notify: Subscriptions 未装配"))
	}
	var out ChurnAnswer
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		subs, err := s.subs.SubscriptionsByIDs(ctx, []uuid.UUID{subID})
		if err != nil {
			return err
		}
		if _, ok := subs[subID]; !ok {
			return ErrChurnLinkInvalid
		}
		inserted, err := s.store.InsertChurnReason(ctx, &model.ChurnReason{SubscriptionID: subID, PeriodEnd: end, Reason: reason})
		if err != nil {
			return err
		}
		stored, _, err := s.store.ChurnReasonOf(ctx, subID, end)
		if err != nil {
			return err
		}
		out = ChurnAnswer{SubscriptionID: subID, Reason: stored, Recorded: inserted}
		return nil
	})
	return out, err
}

func validChurnReason(r string) bool {
	for _, x := range churnReasons {
		if r == x {
			return true
		}
	}
	return false
}

// ChurnReasonStat 是后台看的一种原因的次数：Total 全部，Last30d 近 30 天。
type ChurnReasonStat struct {
	Reason  string
	Total   int64
	Last30d int64
}

// ChurnReasonStats 是三种原因各自的次数（没人选的也列出，记 0），按邮件里的顺序。
func (s *Service) ChurnReasonStats(ctx context.Context) ([]ChurnReasonStat, error) {
	rows, err := s.store.ChurnReasonCounts(ctx, s.now().Add(-30*24*time.Hour))
	if err != nil {
		return nil, err
	}
	out := make([]ChurnReasonStat, 0, len(churnReasons))
	for _, r := range churnReasons {
		st := ChurnReasonStat{Reason: r}
		for _, row := range rows {
			if row.Reason == r {
				st.Total, st.Last30d = row.Total, row.Recent
			}
		}
		out = append(out, st)
	}
	return out, nil
}
