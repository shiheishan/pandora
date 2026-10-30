package kernel

// 按来源地址的探测降级。
//
// 公网节点天天被扫描：认证不过的连接最终都落进回落（probeFallback）或 REALITY 的
// dest 转发，握手阶段也会被只建连不说话的连接占 goroutine 与 fd。这里给两处加
// 「按来源」的上限，并且只对「认证不过又反复来」的来源收紧：
//
//   - 握手并发（beginHandshake）：一个来源同时在握手的连接数。
//   - 回落并发与速率（beginFallback）：一个来源同时占着的回落会话数；降级来源另有
//     令牌桶。
//
// 设计上不会碰到正常用户：
//
//   - 只管认证之前。认证通过的连接不经过这里，已建立的会话不受任何影响。
//   - 只降级、不封死。降级来源的认证成功连接照常放行（握手并发上限还留着 4 个名额，
//     足够一个真客户端在探测流量里挤进来），只是回落与握手并发被压低。
//   - 认证成功过的来源（markGood）七天内完全免限，哪怕它背后同时有扫描器。共享出口
//     （运营商 NAT）里有用户的来源因此不会因为同出口的探测被连累。
//   - 失败计数按 10 分钟半衰期衰减，停手后自己恢复，不需要人工解封。
//   - 键与设备口径一致（core.DeviceKey）：IPv4 按单个地址，IPv6 按 /64。
//
// 状态只在内存里，重启清零；上限 sourceGuardMaxEntries 条，超了先清不活跃的。

import (
	"errors"
	"log/slog"
	"math"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aegispanel/nodeagent/core"
)

const (
	// sourceFailHalfLife 是失败计数的半衰期。
	sourceFailHalfLife = 10 * time.Minute
	// sourceDegradeFails 是降级线：衰减后的失败计数达到它、且没有认证成功记录。
	sourceDegradeFails = 30.0
	// sourceIdleFails 是条目可以删掉的失败计数下限：低于它说明至少过了一个半衰期还没有新的失败。
	// 不能取 1：一次失败后计数略有衰减就会小于 1，逐个来的探测永远累计不起来。
	sourceIdleFails = 0.5
	// sourceGoodTTL 是认证成功记录的有效期。
	sourceGoodTTL = 7 * 24 * time.Hour

	// 同一来源同时在握手的连接数上限。正常一次握手一两个 RTT，几十条并发已经远超
	// 一个真实出口（含运营商 NAT）的瞬时量。
	sourceHandshakeMax         = 128
	sourceHandshakeMaxDegraded = 4

	// 同一来源同时占着的回落会话数上限。
	sourceFallbackMax         = 32
	sourceFallbackMaxDegraded = 2
	// 降级来源的回落令牌桶：每秒补一个，桶深 4。
	sourceFallbackRate  = 1.0
	sourceFallbackBurst = 4.0

	sourceGuardShards     = 16
	sourceGuardMaxEntries = 1 << 16
	// sourceLogEvery 是降级日志的全局最小间隔，避免扫描高峰时刷屏。
	sourceLogEvery = 10 * time.Second
)

// errSourceThrottled 是握手并发超限时返回给调用方的错误；调用方照常关连接。
var errSourceThrottled = errors.New("source throttled: too many concurrent handshakes")

// defaultSourceGuard 是进程级实例：同一台机器的所有入站共享，一个来源扫多个端口也算在一起。
var defaultSourceGuard = newSourceGuard(time.Now)

type sourceEntry struct {
	fails    float64
	failAt   time.Time
	goodTill time.Time
	touched  time.Time
	hs, fb   int
	tokens   float64
	tokenAt  time.Time
	logged   bool // 已记过「降级」日志，恢复后清掉
}

type sourceShard struct {
	mu      sync.Mutex
	entries map[string]*sourceEntry
}

type sourceGuard struct {
	now    func() time.Time
	shards [sourceGuardShards]sourceShard

	throttledHandshakes atomic.Int64
	refusedFallbacks    atomic.Int64
	degradedEvents      atomic.Int64
	lastLog             atomic.Int64 // unix nano
}

func newSourceGuard(now func() time.Time) *sourceGuard {
	g := &sourceGuard{now: now}
	for i := range g.shards {
		g.shards[i].entries = make(map[string]*sourceEntry)
	}
	return g
}

// sourceKey 把对端地址变成来源键；不是 IP（管道、unix 套接字）返回 false，不参与限制。
func sourceKey(addr net.Addr) (string, bool) {
	if addr == nil {
		return "", false
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "", false
	}
	if _, err := parseIPLiteral(host); err != nil {
		return "", false
	}
	return core.DeviceKey(host), true
}

func parseIPLiteral(host string) (net.IP, error) {
	ip := net.ParseIP(host)
	if ip == nil {
		return nil, errors.New("not an ip")
	}
	return ip, nil
}

func (g *sourceGuard) shard(key string) *sourceShard {
	var h uint32 = 2166136261
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	return &g.shards[h%sourceGuardShards]
}

// get 取（必要时建）条目并按时间衰减失败计数。调用方持锁。
func (s *sourceShard) get(key string, now time.Time) *sourceEntry {
	e := s.entries[key]
	if e == nil {
		if len(s.entries) >= sourceGuardMaxEntries/sourceGuardShards {
			s.evict(now)
		}
		e = &sourceEntry{tokens: sourceFallbackBurst, tokenAt: now}
		s.entries[key] = e
	}
	if e.fails > 0 {
		if dt := now.Sub(e.failAt); dt > 0 {
			e.fails *= math.Exp2(-float64(dt) / float64(sourceFailHalfLife))
			e.failAt = now
		}
		if e.fails < 0.01 {
			e.fails = 0
		}
	}
	e.touched = now
	return e
}

func (e *sourceEntry) good(now time.Time) bool { return e.goodTill.After(now) }

func (e *sourceEntry) degraded(now time.Time) bool {
	return !e.good(now) && e.fails >= sourceDegradeFails
}

// idle 表示条目没有任何需要保留的状态，可以删。
func (e *sourceEntry) idle(now time.Time) bool {
	return e.hs == 0 && e.fb == 0 && !e.good(now) && e.fails < sourceIdleFails
}

// evict 在分片满时腾位置：先删不活跃的，还满就删不活跃里最久没动的一批；
// 在途连接数大于 0 的条目永远不删（否则 release 会减出负数）。
func (s *sourceShard) evict(now time.Time) {
	limit := sourceGuardMaxEntries / sourceGuardShards
	for k, e := range s.entries {
		if e.hs == 0 && e.fb == 0 && (e.idle(now) || now.Sub(e.touched) > sourceFailHalfLife) {
			delete(s.entries, k)
		}
	}
	for k, e := range s.entries {
		if len(s.entries) < limit*3/4 {
			break
		}
		if e.hs == 0 && e.fb == 0 {
			delete(s.entries, k)
		}
	}
}

// drop 在条目没有状态时立即删掉，正常流量因此不会在表里留下任何东西。
func (s *sourceShard) drop(key string, e *sourceEntry, now time.Time) {
	if e.idle(now) {
		delete(s.entries, key)
	}
}

// markGood 记一次认证成功。ip 是原始地址串（不带端口）。
func (g *sourceGuard) markGood(ip string) {
	key := core.DeviceKey(ip)
	if _, err := parseIPLiteral(ip); err != nil {
		return
	}
	now := g.now()
	s := g.shard(key)
	s.mu.Lock()
	e := s.get(key, now)
	e.goodTill = now.Add(sourceGoodTTL)
	s.mu.Unlock()
}

// beginHandshake 登记一条开始握手的连接。超限返回 (nil, false)，调用方关连接。
// 返回的 release 在握手结束（成败都要）时调用一次。
func (g *sourceGuard) beginHandshake(addr net.Addr) (release func(), ok bool) {
	key, valid := sourceKey(addr)
	if !valid {
		return func() {}, true
	}
	now := g.now()
	s := g.shard(key)
	s.mu.Lock()
	e := s.get(key, now)
	if !e.good(now) {
		limit := sourceHandshakeMax
		if e.degraded(now) {
			limit = sourceHandshakeMaxDegraded
		}
		if e.hs >= limit {
			s.mu.Unlock()
			g.throttledHandshakes.Add(1)
			return nil, false
		}
	}
	e.hs++
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			t := g.now()
			s.mu.Lock()
			if e.hs > 0 {
				e.hs--
			}
			s.drop(key, e, t)
			s.mu.Unlock()
		})
	}, true
}

// noteFail 记一次「认证没过」：握手失败、协议不对、REALITY 拒绝、认证失败。
func (g *sourceGuard) noteFail(addr net.Addr) {
	key, valid := sourceKey(addr)
	if !valid {
		return
	}
	now := g.now()
	s := g.shard(key)
	s.mu.Lock()
	e := s.get(key, now)
	e.fails++
	e.failAt = now
	becameDegraded := e.degraded(now) && !e.logged
	if becameDegraded {
		e.logged = true
	} else if !e.degraded(now) {
		e.logged = false
	}
	s.mu.Unlock()
	if becameDegraded {
		g.degradedEvents.Add(1)
		g.logDegraded(key)
	}
}

func (g *sourceGuard) logDegraded(key string) {
	nowNano := g.now().UnixNano()
	last := g.lastLog.Load()
	if nowNano-last < int64(sourceLogEvery) || !g.lastLog.CompareAndSwap(last, nowNano) {
		return
	}
	slog.Info("来源被降级（只限制未认证连接，已认证连接不受影响）",
		"source", key,
		"累计握手限流", g.throttledHandshakes.Load(),
		"累计回落拒绝", g.refusedFallbacks.Load(),
		"累计降级来源", g.degradedEvents.Load())
}

// beginFallback 登记一条要占回落名额的连接。超限返回 (nil, false)，调用方直接关连接
// （与全进程名额用尽时的原做法一致）。
func (g *sourceGuard) beginFallback(addr net.Addr) (release func(), ok bool) {
	key, valid := sourceKey(addr)
	if !valid {
		return func() {}, true
	}
	now := g.now()
	s := g.shard(key)
	s.mu.Lock()
	e := s.get(key, now)
	if !e.good(now) {
		limit := sourceFallbackMax
		degraded := e.degraded(now)
		if degraded {
			limit = sourceFallbackMaxDegraded
		}
		// 先看并发再扣令牌：被并发上限拒掉的那次不该消耗令牌。
		if e.fb >= limit {
			s.mu.Unlock()
			g.refusedFallbacks.Add(1)
			return nil, false
		}
		if degraded {
			e.tokens = math.Min(sourceFallbackBurst, e.tokens+sourceFallbackRate*now.Sub(e.tokenAt).Seconds())
			e.tokenAt = now
			if e.tokens < 1 {
				s.mu.Unlock()
				g.refusedFallbacks.Add(1)
				return nil, false
			}
			e.tokens--
		}
	}
	e.fb++
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			t := g.now()
			s.mu.Lock()
			if e.fb > 0 {
				e.fb--
			}
			s.drop(key, e, t)
			s.mu.Unlock()
		})
	}, true
}
