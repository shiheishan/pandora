package service

// 节点侧使用与扫描的关联读（给后台防御中心的 IP 画像、账号画像和行为规则用）。
//
// 数据来源三处：在线设备每日历史（node_usage_daily，设备键只有 HMAC 摘要）、每订阅每节点每小时流量、
// 节点防御层的小时汇总。它们之间靠设备键对上：拿一个明文 IP 现算设备键摘要，去在线历史里找哪些订阅用过它；
// 反过来摘要不能还原成 IP，所以也不存在「由账号查出明文来源」的路径。

import (
	"context"
	"encoding/hex"
	"errors"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/node/repo"
	"github.com/aegispanel/aegis/internal/pkg/crypto"
)

const (
	// UsageRetentionDays 是在线设备每日历史的保留期。
	UsageRetentionDays = 90
	// UsageMaxWindowDays 是单次读取的最大回看天数。
	UsageMaxWindowDays = 31
	// 扫描关联：回看天数不超过防御小时汇总的保留期；至少这么多条事件才算「被扫描类信号标过」。
	scannerLinkDays      = 7
	scannerLinkMinEvents = 3
	scannerLinkMaxRows   = 2000
)

// usageLoc 是「一天」的口径：北京时间，和 guard 的每日拉取汇总一致。
var usageLoc = time.FixedZone("CST", 8*3600)

// scannerScenarios 是算作「扫描类」的场景编号：多端口探测（9）、内核层端口扫描（11）、ClientHello 命中扫描工具指纹（12）。
// 其余场景（握手失败、认证失败等）真用户的网络抖动也会触发，不用来关联账号。
var scannerScenarios = []int16{9, 11, 12}

func usageDay(t time.Time) time.Time { return t.In(usageLoc) }

func clampDays(days int) int {
	if days < 1 {
		return 1
	}
	return min(days, UsageMaxWindowDays)
}

// deviceHash 算一个来源地址的设备键摘要（小写 hex）。
func (s *Service) deviceHash(a netip.Addr) (string, error) {
	if s.keys == nil {
		return "", errors.New("node: 在线设备键的 HMAC 密钥未装配")
	}
	return hex.EncodeToString(s.keys.HMAC(crypto.InfoHMACNodeDevice, []byte(deviceKey(a)))), nil
}

// recordUsageDaily 把这一批在线设备记进当天的历史；是遥测，失败只返回错误由调用方记日志，不挡在线上报。
func (s *Service) recordUsageDaily(ctx context.Context, rows []repo.AliveRow) error {
	now := s.now().UTC().Truncate(time.Microsecond)
	return s.repo.UpsertUsageDaily(ctx, usageDay(now), now, aliveRefresh, rows)
}

// DeviceHolder 是一个来源地址的设备键在节点上被某订阅使用的合计。
type DeviceHolder struct {
	SubscriptionID uuid.UUID
	Nodes          int
	Days           int
	Hits           int
	First          time.Time
	Last           time.Time
}

// DeviceHolders 回答「这个来源地址近 days 天在节点上被哪些订阅用过」，最近用的在前。
// 来源不是有效地址时返回空。
func (s *Service) DeviceHolders(ctx context.Context, ip string, days int) ([]DeviceHolder, error) {
	a, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return nil, nil
	}
	h, err := s.deviceHash(a)
	if err != nil {
		return nil, err
	}
	days = clampDays(days)
	rows, err := s.repo.UsageHoldersByHash(ctx, []string{h}, usageDay(s.now().AddDate(0, 0, -(days-1))))
	if err != nil {
		return nil, err
	}
	out := make([]DeviceHolder, 0, len(rows))
	for _, r := range rows {
		out = append(out, DeviceHolder{SubscriptionID: r.SubscriptionID, Nodes: r.Nodes, Days: r.Days, Hits: r.Hits, First: r.First, Last: r.Last})
	}
	return out, nil
}

// UsageDay 是一个账号一天在节点上的合计。
type UsageDay struct {
	Day     time.Time
	Devices int
	Nodes   int
	Bytes   int64
}

// UsageNode 是一个账号在一个节点上的合计。
type UsageNode struct {
	NodeID  uuid.UUID
	Name    string
	Devices int
	Days    int
	Last    time.Time
	Bytes   int64
}

// AccountUsage 是一个账号（可有多个订阅）近 N 天在节点上的使用。
type AccountUsage struct {
	Days  []UsageDay
	Nodes []UsageNode
}

// AccountUsage 汇总订阅集合近 days 天的每日设备数、节点数、流量和各节点分布。流量按实际字节（未乘倍率）。
func (s *Service) AccountUsage(ctx context.Context, subIDs []uuid.UUID, days int) (AccountUsage, error) {
	out := AccountUsage{Days: []UsageDay{}, Nodes: []UsageNode{}}
	if len(subIDs) == 0 {
		return out, nil
	}
	days = clampDays(days)
	since := usageDay(s.now().AddDate(0, 0, -(days - 1)))
	sinceDay := time.Date(since.Year(), since.Month(), since.Day(), 0, 0, 0, 0, usageLoc)
	dayRows, err := s.repo.UsageDays(ctx, subIDs, sinceDay)
	if err != nil {
		return out, err
	}
	nodeRows, err := s.repo.UsageNodes(ctx, subIDs, sinceDay)
	if err != nil {
		return out, err
	}
	traffic, err := s.repo.UsageTraffic(ctx, subIDs, sinceDay)
	if err != nil {
		return out, err
	}
	dayBytes := map[string]int64{}
	nodeBytes := map[uuid.UUID]int64{}
	for _, t := range traffic {
		dayBytes[t.Day.Format("2006-01-02")] += t.Bytes
		nodeBytes[t.NodeID] += t.Bytes
	}
	seen := map[string]bool{}
	for _, r := range dayRows {
		k := r.Day.Format("2006-01-02")
		seen[k] = true
		out.Days = append(out.Days, UsageDay{Day: r.Day, Devices: r.Devices, Nodes: r.Nodes, Bytes: dayBytes[k]})
	}
	// 有流量但当天没有在线设备记录的日子（在线上报断档）也要列出来
	for k, b := range dayBytes {
		if seen[k] {
			continue
		}
		if d, err := time.ParseInLocation("2006-01-02", k, usageLoc); err == nil {
			out.Days = append(out.Days, UsageDay{Day: d, Bytes: b})
		}
	}
	sort.Slice(out.Days, func(i, j int) bool { return out.Days[i].Day.Before(out.Days[j].Day) })
	for _, r := range nodeRows {
		out.Nodes = append(out.Nodes, UsageNode{NodeID: r.NodeID, Name: r.Name, Devices: r.Devices, Days: r.Days, Last: r.Last, Bytes: nodeBytes[r.NodeID]})
	}
	return out, nil
}

// 行为规则用的阈值。
const (
	// 一天里不同设备键 ≥ ruleDevicesPerDay，且这样的天数 ≥ ruleDevicesDays，算「多设备」。
	// 设备键就是来源地址，手机在 Wi-Fi 与蜂窝网络间切换也会换，所以门槛放得高、分数低。
	ruleDevicesPerDay = 10
	ruleDevicesDays   = 2
	// 同一设备键被 ≥ ruleSharedAccounts 个不同订阅用过，算「设备被多个账号共用」。
	ruleSharedAccounts = 3
	// 规则回看天数。
	ruleWindowDays = 7
)

// ScannerLink 是账号的一个设备键同时被节点防御层标过扫描类信号。
type ScannerLink struct {
	SubscriptionID uuid.UUID
	Events         int64
	Scenarios      []int
	LastSeen       time.Time
}

// RuleFacts 是行为规则要用的节点侧事实，键是订阅 id（调用方再换成账号）。
type RuleFacts struct {
	// DeviceDays 是订阅一天不同设备键数达到门槛的天数，MaxDevices 是其中最大值
	DeviceDays map[uuid.UUID]int
	MaxDevices map[uuid.UUID]int
	// SharedWith 是订阅的设备键里被最多其他订阅共用的那个的「其他订阅数」
	SharedWith map[uuid.UUID]int
	Scanner    map[uuid.UUID]ScannerLink
}

// RuleFacts 一次算出近 7 天的节点侧规则事实：每订阅多设备天数、设备键共用、扫描关联。读失败整体返回错误，由调用方决定跳过这一类规则。
func (s *Service) RuleFacts(ctx context.Context) (RuleFacts, error) {
	out := RuleFacts{DeviceDays: map[uuid.UUID]int{}, MaxDevices: map[uuid.UUID]int{}, SharedWith: map[uuid.UUID]int{}, Scanner: map[uuid.UUID]ScannerLink{}}
	now := s.now()
	since := usageDay(now.AddDate(0, 0, -(ruleWindowDays - 1)))
	counts, err := s.repo.UsageDeviceCounts(ctx, since, ruleDevicesPerDay)
	if err != nil {
		return out, err
	}
	for _, c := range counts {
		out.DeviceDays[c.SubscriptionID]++
		out.MaxDevices[c.SubscriptionID] = max(out.MaxDevices[c.SubscriptionID], c.Devices)
	}
	for k, n := range out.DeviceDays {
		if n < ruleDevicesDays {
			delete(out.DeviceDays, k)
			delete(out.MaxDevices, k)
		}
	}
	shared, err := s.repo.UsageSharedHashes(ctx, since, ruleSharedAccounts)
	if err != nil {
		return out, err
	}
	for _, r := range shared {
		out.SharedWith[r.SubscriptionID] = max(out.SharedWith[r.SubscriptionID], r.Subs-1)
	}
	return out, s.scannerLinks(ctx, now, &out)
}

// scannerLinks 找「既被节点防御层标过扫描信号、又被某订阅当设备用过」的来源：
// 对近期扫描类来源逐个现算设备键摘要，一条语句去在线历史里反查。
func (s *Service) scannerLinks(ctx context.Context, now time.Time, out *RuleFacts) error {
	srcs, err := s.repo.ScannerSources(ctx, now.AddDate(0, 0, -scannerLinkDays), scannerScenarios, scannerLinkMinEvents, scannerLinkMaxRows)
	if err != nil || len(srcs) == 0 {
		return err
	}
	bySource := map[string]repo.ScannerSource{} // 摘要 -> 来源
	hashes := make([]string, 0, len(srcs))
	for _, sr := range srcs {
		a, err := netip.ParseAddr(sr.Source)
		if err != nil {
			continue
		}
		h, err := s.deviceHash(a)
		if err != nil {
			return err
		}
		if _, dup := bySource[h]; !dup {
			bySource[h] = sr
			hashes = append(hashes, h)
		}
	}
	holders, err := s.repo.UsageHoldersByHash(ctx, hashes, usageDay(now.AddDate(0, 0, -(scannerLinkDays-1))))
	if err != nil {
		return err
	}
	for _, h := range holders {
		sr := bySource[h.IPHash]
		link := out.Scanner[h.SubscriptionID]
		if sr.Events < link.Events {
			continue // 同一订阅有多个扫描来源时留事件最多的一个
		}
		link = ScannerLink{SubscriptionID: h.SubscriptionID, Events: sr.Events, Scenarios: parseScenarios(sr.Scenarios), LastSeen: sr.LastSeen}
		out.Scanner[h.SubscriptionID] = link
	}
	return nil
}

func parseScenarios(s string) []int {
	var out []int
	for _, p := range strings.Split(s, ",") {
		n := 0
		for _, c := range p {
			if c < '0' || c > '9' {
				n = -1
				break
			}
			n = n*10 + int(c-'0')
		}
		if n > 0 {
			out = append(out, n)
		}
	}
	return out
}
