package service

// 防御总览（GET /v1/node-defense/overview）的读侧。

import (
	"context"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/node/repo"
	"github.com/aegispanel/aegis/internal/pkg/defprofile"
	"github.com/aegispanel/aegis/internal/pkg/ipintel"
)

const (
	// DefenseOverviewDefaultHours 与 DefenseOverviewMaxHours 是总览窗口（小时）的缺省与上限（小时汇总保留 30 天）。
	DefenseOverviewDefaultHours = 24
	DefenseOverviewMaxHours     = DefenseHourlyRetentionDays * 24
	// DefenseOverviewTopSources 是来源排行的条数。
	DefenseOverviewTopSources = 20
)

// DefenseScenarioNames 是场景编号到名字的对照，与节点内核的 Scenario 名字和线格式 DefenseScenario 一一对应
// （grpc 包的 TestDefenseScenarioNamesMatchWire 钉住）。新场景只追加。
var DefenseScenarioNames = map[int]string{
	1: "reality_reject", 2: "tls_garbage", 3: "handshake_reset", 4: "slow_handshake", 5: "protocol_garbage",
	6: "auth_fail", 7: "replay_hit", 8: "fallback_abuse", 9: "multi_port", 10: "handshake_throttled",
	11: "syn_scan", 12: "scanner_fp",
}

// DefenseScenarioName 返回场景名；编号未知（节点比面板新）时返回 "scenario_<n>"。
func DefenseScenarioName(n int) string {
	if s, ok := DefenseScenarioNames[n]; ok {
		return s
	}
	return "scenario_" + strconv.Itoa(n)
}

// DefenseServerView 是总览里一台服务器的最近一份防御上报（与库里一行同形）；handler 经它取类型，不碰 repo。
type DefenseServerView = repo.DefenseServerRow

// DefenseOverviewView 是总览页要的读数。
type DefenseOverviewView struct {
	WindowHours int
	GeneratedAt time.Time
	Totals      repo.DefenseTotalsRow
	Scenarios   []DefenseScenarioView
	Hours       []repo.DefenseHourRow
	Sources     []DefenseSourceView
	Servers     []DefenseServerView
	// Effective 是每台服务器的有效开关（全局与所在池覆盖取最保守的一档）。总览页的「期望」列用它，
	// 而不是全局那一份——否则有池覆盖的节点会被误判成「待应用」。读失败时为空，页面退回按全局显示。
	Effective map[uuid.UUID]repo.DefenseEffRow
	// Settings 是全局开关（没有覆盖的服务器就用它）。读失败时为零值，页面只靠 Effective。
	Settings DefenseSettings
	// Intel 是 IP 情报数据集的状态；读不到时为 nil。
	Intel *IPIntelStatusView
	// Lists 是前缀名单（Tor 出口、云厂商地址段）各自的状态；读失败为空。
	Lists []IPListStatusView
}

// DefenseScenarioView 是一个场景的合计。
type DefenseScenarioView struct {
	Code    int
	Name    string
	Events  int64
	Sources int64
}

// DefenseSourceView 是来源排行里的一行。
type DefenseSourceView struct {
	Source      string
	Events      int64
	MaxLevel    int
	Scenarios   []string
	Servers     int64
	FirstSeen   time.Time
	LastSeen    time.Time
	ObserveOnly bool
	// Class 是来源的网络归类（ASN 表 + ip2region）；没有数据时是 unknown。
	Class ipintel.Class
	// Risk 是来源画像（评分 + 证据，仅建议）；读不到数据时为 nil。
	Risk *defprofile.Result
}

// DefenseOverview 读最近 hours 小时的防御总览；hours 非法（≤0 或超限）取缺省 / 上限。
func (s *Service) DefenseOverview(ctx context.Context, hours int) (DefenseOverviewView, error) {
	switch {
	case hours <= 0:
		hours = DefenseOverviewDefaultHours
	case hours > DefenseOverviewMaxHours:
		hours = DefenseOverviewMaxHours
	}
	now := s.now().UTC()
	since := now.Add(-time.Duration(hours) * time.Hour).Truncate(time.Hour)
	o, err := s.repo.DefenseOverviewSince(ctx, since, DefenseOverviewTopSources)
	if err != nil {
		return DefenseOverviewView{}, err
	}
	v := DefenseOverviewView{WindowHours: hours, GeneratedAt: now, Totals: o.Totals, Hours: o.Hours, Servers: o.Servers}
	for _, sc := range o.Scenarios {
		v.Scenarios = append(v.Scenarios, DefenseScenarioView{
			Code: int(sc.Scenario), Name: DefenseScenarioName(int(sc.Scenario)), Events: sc.Events, Sources: sc.Sources,
		})
	}
	for _, src := range o.Sources {
		var names []string
		for _, f := range strings.Split(src.Scenarios, ",") {
			if n, err := strconv.Atoi(f); err == nil {
				names = append(names, DefenseScenarioName(n))
			}
		}
		row := DefenseSourceView{
			Source: src.Source, Events: src.Events, MaxLevel: int(src.MaxLevel), Scenarios: names, Servers: src.Servers,
			FirstSeen: src.FirstSeen.UTC(), LastSeen: src.LastSeen.UTC(), ObserveOnly: src.ObserveOnly,
			Class: ipintel.Class{Kind: ipintel.KindUnknown},
		}
		if ip, err := netip.ParseAddr(strings.TrimSuffix(src.Source, "/64")); err == nil {
			row.Class = s.ClassifySource(ctx, ip)
		}
		v.Sources = append(v.Sources, row)
	}
	if len(v.Sources) > 0 {
		raw := make([]string, len(v.Sources))
		for i, r := range v.Sources {
			raw[i] = r.Source
		}
		profiles := s.ProfileSources(ctx, raw)
		for i := range v.Sources {
			if p, ok := profiles[v.Sources[i].Source]; ok {
				v.Sources[i].Risk = &p
			}
		}
	}
	// 数据集状态读失败不拖垮总览：只是页面上看不到这一块。
	if st, err := s.IPIntelStatus(ctx); err == nil {
		v.Intel = &st
	}
	if ls, err := s.IPListStatus(ctx); err == nil {
		v.Lists = ls
	}
	// 全局开关与每台服务器的有效开关：读失败不拖垮总览（页面退回按全局显示）。
	if g, err := s.DefenseSettings(ctx); err == nil {
		v.Settings = g
	}
	if len(o.Servers) > 0 {
		ids := make([]uuid.UUID, 0, len(o.Servers))
		for _, sv := range o.Servers {
			ids = append(ids, sv.ServerID)
		}
		if eff, err := s.repo.EffectiveDefense(ctx, ids); err == nil {
			v.Effective = eff
		}
	}
	return v, nil
}
