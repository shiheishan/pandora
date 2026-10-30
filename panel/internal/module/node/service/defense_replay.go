package service

// 误判回放（DEF-305）：把「认证成功的用户来自机房网段」记下来，启用「封国内机房」之前先看这份记录。
// 在线上报里的用户已经通过了节点认证（有效 uid 且在名单内），他们的来源若落在被判为机房 / 扫描器的网段里，
// 说明封这个网段会误伤真人（公司出口、校园云桌面、自家中转、合作机房）。
// 只记机房 / 扫描器类来源的 IP 前缀与归类，不记用户、订阅、节点；保留 30 天（retention.go）。

import (
	"context"
	"net/netip"
	"sort"
	"time"

	"github.com/aegispanel/aegis/internal/pkg/ipintel"
)

const (
	// DefenseReplayMinDays 是「封国内机房」启用前至少要观察的天数。
	DefenseReplayMinDays = 30
	// replayMaxSources 是一次回放最多列出的来源数（超出只给总数）。
	replayMaxSources = 500
	// recordAuthMax 限制一批在线上报里最多记多少个新来源，防异常上报放大写入。
	recordAuthMax = 200
)

// recordAuthSources 记一批认证成功的来源里属于机房 / 扫描器类的那些。失败只丢这次记录，不影响在线上报本身。
func (s *Service) recordAuthSources(ctx context.Context, entries []OnlineEntry) {
	now := s.now().UTC().Truncate(time.Microsecond)
	if !s.obsStarted.Load() {
		if err := s.repo.StartDefenseObservation(ctx, now); err != nil {
			return
		}
		s.obsStarted.Store(true)
	}
	seen := map[string]bool{}
	n := 0
	for _, e := range entries {
		for _, ip := range e.IPs {
			if !ip.IsValid() {
				continue
			}
			p := sourcePrefix(ip)
			key := p.Addr().String()
			if seen[key] {
				continue
			}
			seen[key] = true
			c := s.ClassifySource(ctx, p.Addr())
			if c.Kind != ipintel.KindDatacenter && c.Kind != ipintel.KindScanner {
				continue
			}
			if n++; n > recordAuthMax {
				return
			}
			_ = s.repo.UpsertAuthSource(ctx, authSourceRow(key, c), now)
		}
	}
}

// ReplaySource 是回放里的一个来源。
type ReplaySource struct {
	Source     string // IPv4 地址或 IPv6 /64 前缀地址
	Class      ipintel.Class
	FirstSeen  time.Time
	LastSeen   time.Time
	Hits       int64
	Exemption  ExemptionSource // 空表示没有任何豁免
	ExemptNote string
}

// ReplayReport 是误判回放的结果。
type ReplayReport struct {
	// ObservedSince 是开始记录的时间；nil 表示还没记过。
	ObservedSince *time.Time
	ObservedDays  int
	// DomesticSources 是认证成功过的国内机房 / 扫描器类来源（最多 replayMaxSources 个，高置信度、未覆盖的在前）。
	DomesticSources []ReplaySource
	DomesticTotal   int
	// Uncovered 是还没被自家服务器或人工豁免覆盖的数量（自学习豁免不算：它只是运行期的保护，不代表有人看过）。
	Uncovered     int
	HighUncovered int
	// OverseasDatacenter 是认证成功过的境外机房来源数，仅供参考（境外机房不受「封国内机房」影响）。
	OverseasDatacenter int
	GateOK             bool
	GateReasons        []string
}

// DomesticDatacenterReplay 生成回放报告与启用门禁结论。
func (s *Service) DomesticDatacenterReplay(ctx context.Context) (ReplayReport, error) {
	now := s.now().UTC()
	rep := ReplayReport{DomesticSources: []ReplaySource{}, GateReasons: []string{}}
	since, err := s.repo.DefenseObservationStart(ctx)
	if err != nil {
		return rep, err
	}
	if since != nil {
		t := since.UTC()
		rep.ObservedSince = &t
		if d := now.Sub(t); d > 0 {
			rep.ObservedDays = int(d / (24 * time.Hour))
		}
	}
	rows, err := s.repo.ListAuthSources(ctx, now.AddDate(0, 0, -DefenseAuthSourceRetentionDays))
	if err != nil {
		return rep, err
	}
	set, err := s.loadExemptions(ctx, now, true)
	if err != nil {
		return rep, err
	}
	strict := set
	strict.learned = nil
	for _, r := range rows {
		ip, err := netip.ParseAddr(r.Source)
		if err != nil {
			continue
		}
		if r.Kind == string(ipintel.KindDatacenter) && !r.Domestic {
			rep.OverseasDatacenter++
			continue
		}
		if !r.Domestic {
			continue
		}
		p := sourcePrefix(ip)
		src := ReplaySource{Source: r.Source, Class: classFromRow(r), FirstSeen: r.FirstSeen.UTC(), LastSeen: r.LastSeen.UTC(), Hits: r.Hits}
		if how, note, ok := strict.match(p); ok {
			src.Exemption, src.ExemptNote = how, note
		} else {
			rep.Uncovered++
			if r.Confidence == string(ipintel.ConfHigh) {
				rep.HighUncovered++
			}
			if how, note, ok := set.match(p); ok {
				src.Exemption, src.ExemptNote = how, note
			}
		}
		rep.DomesticSources = append(rep.DomesticSources, src)
	}
	rep.DomesticTotal = len(rep.DomesticSources)
	sort.SliceStable(rep.DomesticSources, func(i, j int) bool {
		a, b := rep.DomesticSources[i], rep.DomesticSources[j]
		if ac, bc := coveredStrict(a), coveredStrict(b); ac != bc {
			return !ac
		}
		if ah, bh := a.Class.Confidence == ipintel.ConfHigh, b.Class.Confidence == ipintel.ConfHigh; ah != bh {
			return ah
		}
		if !a.LastSeen.Equal(b.LastSeen) {
			return a.LastSeen.After(b.LastSeen)
		}
		return a.Source < b.Source
	})
	if len(rep.DomesticSources) > replayMaxSources {
		rep.DomesticSources = rep.DomesticSources[:replayMaxSources]
	}
	switch {
	case rep.ObservedSince == nil:
		rep.GateReasons = append(rep.GateReasons, "还没开始记录认证来源，需要先观察至少 30 天")
	case rep.ObservedDays < DefenseReplayMinDays:
		rep.GateReasons = append(rep.GateReasons, "观察期不足 30 天")
	}
	if rep.Uncovered > 0 {
		rep.GateReasons = append(rep.GateReasons, "还有认证成功过的国内机房来源没有登记豁免，需要逐个确认")
	}
	rep.GateOK = len(rep.GateReasons) == 0
	return rep, nil
}

func coveredStrict(r ReplaySource) bool {
	return r.Exemption == ExemptInfra || r.Exemption == ExemptManual
}

// DomesticDatacenterGate 是「封国内机房」策略启用前的代码门禁：观察期满 30 天，且认证成功过的国内机房来源全部有豁免登记。
// 不满足返回原因；读不到数据也算不通过（宁可不放行）。
func (s *Service) DomesticDatacenterGate(ctx context.Context) (ok bool, reasons []string, err error) {
	rep, err := s.DomesticDatacenterReplay(ctx)
	if err != nil {
		return false, []string{"读取回放数据失败，不能启用"}, err
	}
	return rep.GateOK, rep.GateReasons, nil
}
