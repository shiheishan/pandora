package service

import (
	"context"
	"net/netip"
	"sync"
	"time"
)

// 自家中转合并（用户 2026-11-22 定）：经我们自己的中转 / 入口 / CDN 进来的连接，节点看到的来源是中转机地址，
// 不是用户；日抛机一天换很多个，逐个地址存只会让 access_daily 行数膨胀、徒增存储写入。
// 这些桶入账时把来源换成占位地址 RelaySrc 并进同一行；连接数、失败数、活跃分钟照加，不丢，也不判断谁是用户。

// RelaySrc 是「自家中转」的占位来源地址（0.0.0.0），读出时前端显示成「自家中转」。
var RelaySrc = netip.IPv4Unspecified()

const (
	// relayMinUsers 是自动判定中转的阈值：同一份上报里，一个来源地址服务了这么多个不同账号，按中转处理。
	// 沿用总分榜里「被 ≥20 个用户当来源的入口」的口径。
	relayMinUsers = 20
	// ownCacheTTL、ownCacheMax：登记查询（读库）结果的进程内缓存，免得每份上报对每个来源地址各查一次。
	ownCacheTTL = 5 * time.Minute
	ownCacheMax = 50000
)

// OwnAddr 回答地址是不是自家服务器或标成「自己的机器」的网段（security 模块实现）。可选：没注入就只靠自动判定。
type OwnAddr interface {
	IsOwnAddr(ctx context.Context, addr netip.Addr) (bool, error)
}

// UseOwnAddr 只在启动装配时调用（不并发安全）。
func (s *Service) UseOwnAddr(o OwnAddr) { s.own = o }

type ownEntry struct {
	own bool
	at  time.Time
}

// ownCache 缓存登记查询结果；满了就整个清掉重来（简单、有界）。
type ownCache struct {
	mu sync.Mutex
	m  map[netip.Addr]ownEntry
}

func (c *ownCache) get(a netip.Addr, now time.Time) (own, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, found := c.m[a]
	if !found || now.Sub(e.at) > ownCacheTTL {
		return false, false
	}
	return e.own, true
}

func (c *ownCache) put(a netip.Addr, own bool, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil || len(c.m) >= ownCacheMax {
		c.m = map[netip.Addr]ownEntry{}
	}
	c.m[a] = ownEntry{own: own, at: now}
}

// isOwn 查一个地址是不是登记在册的自家地址；查询出错按「不是」处理（宁可多存一行，不把真用户来源误并），出错不缓存。
func (s *Service) isOwn(ctx context.Context, a netip.Addr) bool {
	if s.own == nil {
		return false
	}
	now := s.now()
	if own, ok := s.ownCache.get(a, now); ok {
		return own
	}
	own, err := s.own.IsOwnAddr(ctx, a)
	if err != nil {
		return false
	}
	s.ownCache.put(a, own, now)
	return own
}

// relaySet 找出这份上报里属于自家中转的来源：同一份里服务了 ≥relayMinUsers 个账号的地址，加上登记在册的自家地址。
func (s *Service) relaySet(ctx context.Context, r Report) map[netip.Addr]bool {
	users := map[netip.Addr]map[int64]struct{}{}
	for _, w := range r.Windows {
		for _, b := range w.Buckets {
			if !b.Src.IsValid() || b.NodeUID <= 0 {
				continue
			}
			a := b.Src.Unmap()
			m := users[a]
			if m == nil {
				m = map[int64]struct{}{}
				users[a] = m
			}
			m[b.NodeUID] = struct{}{}
		}
	}
	out := map[netip.Addr]bool{}
	for a, m := range users {
		if len(m) >= relayMinUsers || s.isOwn(ctx, a) {
			out[a] = true
		}
	}
	return out
}
