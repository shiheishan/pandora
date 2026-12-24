package service

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/identity/model"
)

// SignupSource 是访客第一次落地时带来的来源：用户端在落地时存下，注册完成时随请求交上来。
// 不记 IP、不记完整网址（xiaobai 12-24 缺省规则）。
type SignupSource struct {
	ReferrerHost string     // 来路网站的主机名
	Channel      string     // 链接上的渠道标记（?from=）
	InviteCode   string     // 链接上的邀请码（?invite=），与注册时填的码可以不同
	LandedAt     *time.Time // 落地时刻（浏览器的钟）
}

// signupLandedMaxAge 是落地时刻最早认到多久以前：浏览器存的来源只留 30 天，再早的是钟不对，丢掉时刻、来源照记。
const signupLandedMaxAge = 60 * 24 * time.Hour

var (
	signupHostRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,252}$`)
	signupIPv4Re    = regexp.MustCompile(`^[0-9.]+$`)
	signupChannelRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,31}$`)
	signupInviteRe  = regexp.MustCompile(`^[A-Z0-9]{1,32}$`)
)

// cleanSignupSource 把交上来的来源规整成要落库的一行：不合格式的一项记为空，不挡注册（来源只是参考）。
// 主机名去掉开头的 www.（同一个站算一个来源），渠道标记转小写，邀请码转大写（与邀请链接同口径）。
func cleanSignupSource(userID uuid.UUID, in SignupSource, now time.Time) model.UserSignupSource {
	out := model.UserSignupSource{UserID: userID}
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(in.ReferrerHost)), ".")
	host = strings.TrimPrefix(host, "www.")
	// 不记 IP：全是数字和点的主机名（IPv4 及其简写）丢掉；IPv6 带冒号、方括号，过不了 signupHostRe
	if signupHostRe.MatchString(host) && !signupIPv4Re.MatchString(host) {
		out.ReferrerHost = &host
	}
	if ch := strings.ToLower(strings.TrimSpace(in.Channel)); signupChannelRe.MatchString(ch) {
		out.Channel = &ch
	}
	if code := strings.ToUpper(strings.TrimSpace(in.InviteCode)); signupInviteRe.MatchString(code) {
		out.InviteCode = &code
	}
	if in.LandedAt != nil && !in.LandedAt.After(now.Add(5*time.Minute)) && in.LandedAt.After(now.Add(-signupLandedMaxAge)) {
		at := in.LandedAt.UTC()
		out.LandedAt = &at
	}
	return out
}

// SignupWithSource 是一个经用户端注册的账号与它的来源；没有的一项为空串。
type SignupWithSource struct {
	UserID       uuid.UUID
	At           time.Time // 注册时刻
	ReferrerHost string
	Channel      string
	InviteCode   string
}

// SignupsWithSource 给后台「按来源看」：注册时刻落在 [from, to) 的账号与来源。
// 只有走完用户端注册的账号有来源行（00246 之后注册的）；后台生成、分销挂靠的账号不在里面。
func (s *Service) SignupsWithSource(ctx context.Context, from, to time.Time) ([]SignupWithSource, error) {
	rows, err := s.repo.SignupSources(ctx, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]SignupWithSource, len(rows))
	for i, r := range rows {
		out[i] = SignupWithSource{UserID: r.UserID, At: r.CreatedAt, ReferrerHost: r.ReferrerHost, Channel: r.Channel, InviteCode: r.InviteCode}
	}
	return out, nil
}

// InviteVisitsByCode 按邀请码（大写）汇总日子在 [fromDay, toDay) 的打开次数；日子是站点时区的 YYYY-MM-DD。
func (s *Service) InviteVisitsByCode(ctx context.Context, fromDay, toDay string) (map[string]int64, error) {
	rows, err := s.repo.InviteVisitsByCode(ctx, fromDay, toDay)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.Code] = r.Visits
	}
	return out, nil
}

// LastLogins 批量取用户最近一次登录的时刻；没登录过的不在结果里。
func (s *Service) LastLogins(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]time.Time, error) {
	rows, err := s.repo.LastLogins(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]time.Time, len(rows))
	for _, r := range rows {
		out[r.ID] = r.LastLoginAt
	}
	return out, nil
}
