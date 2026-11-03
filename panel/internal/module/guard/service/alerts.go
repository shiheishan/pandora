package service

import (
	"context"
	"strconv"
	"time"

	"go.uber.org/zap"

	plog "github.com/aegispanel/aegis/internal/pkg/log"
)

// Alert 是一条要发给管理员群组的告警；字段与 notify 的 DefenseAlert 一一对应。
type Alert struct {
	Key, Title, Server, Detail, Advice string
}

// Alerter 把告警排进管理员群组（Telegram）；没配群组时什么都不发、返回 false。notify 经 app 的适配器满足。
type Alerter interface {
	NotifyAdminsDefense(ctx context.Context, a Alert) (bool, error)
}

// UseAlerter 接上告警出口。
func (s *Service) UseAlerter(a Alerter) { s.alerter = a }

// leakEvent 是 Check 里发现「同一令牌来源 IP 数到了阈值」时留给后台循环的一条记录。
type leakEvent struct {
	hash string
	n    int
	ip   string
}

// noteLeak 在热路径里只做非阻塞入队：同一令牌 24 小时只提一次（Redis 标志），队列满了就丢。
func (s *Service) noteLeak(ctx context.Context, hash, ip string, n int) {
	if s.redis == nil {
		return
	}
	ok, err := s.redis.SetNX(ctx, "guard:tleak:"+hash[:16], 1, distinctWindow).Result()
	if err != nil || !ok {
		return
	}
	select {
	case s.leaks <- leakEvent{hash: hash, n: n, ip: ip}:
	default:
	}
}

// hitVerdict 报告这个结果算不算「命中」（统计与告警都用）：被拦、本应拦、给了假订阅、本应给假订阅。
func hitVerdict(v string) bool {
	return v == VerdictBlocked || v == VerdictChallenged || v == VerdictWouldBlock || v == VerdictHoneypot || v == VerdictWouldHoneypot
}

// checkAlerts 由后台循环定时调：把积下的疑似泄露发出去，再看这个小时的命中数有没有到阈值。
func (s *Service) checkAlerts(ctx context.Context) {
	if s.alerter == nil {
		return
	}
	snap := s.snap.Load()
drain:
	for {
		select {
		case l := <-s.leaks:
			s.send(ctx, Alert{
				Key:    "guard-leak:" + l.hash[:16] + ":" + strconv.FormatInt(s.clock().Unix()/86400, 10),
				Title:  "订阅疑似泄露",
				Server: "订阅防御",
				Detail: "一份订阅 24 小时内换了 " + strconv.Itoa(l.n) + " 个来源 IP（令牌指纹 " + l.hash[:12] + "，最近一次来自 " + l.ip + "）",
				Advice: "到「安全与运维 › 溯源总览 › 订阅排行」按来源 IP 数排序找到这份订阅，确认后给用户换链接。",
			})
		default:
			break drain
		}
	}
	if snap.alertHitsPerHour <= 0 {
		return
	}
	hour := s.clock().Truncate(time.Hour).Unix()
	s.mu.Lock()
	hits := s.hits[hour]
	for h := range s.hits {
		if h < hour-3600 {
			delete(s.hits, h)
		}
	}
	s.mu.Unlock()
	if hits >= int64(snap.alertHitsPerHour) {
		s.send(ctx, Alert{
			Key:    "guard-surge:" + strconv.FormatInt(hour, 10),
			Title:  "订阅防御命中数突增",
			Server: "订阅防御",
			Detail: "这个小时已有 " + strconv.FormatInt(hits, 10) + " 次请求命中防御规则（告警线 " + strconv.Itoa(snap.alertHitsPerHour) + "）",
			Advice: "到「网络 › 防御 › 订阅防御」看命中原因和来源；确认是扫描后可把来源加入拦截名单。",
		})
	}
}

func (s *Service) send(ctx context.Context, a Alert) {
	if _, err := s.alerter.NotifyAdminsDefense(ctx, a); err != nil {
		plog.From(ctx).Warn("防御告警发送失败", zap.String("key", a.Key), zap.Error(err))
	}
}
