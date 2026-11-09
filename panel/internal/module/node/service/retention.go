package service

import (
	"context"
	"fmt"
	"time"
)

// 保留期（产品定）：原始追加数据 31 天，小时汇总 400 天。
// 安装令牌：没用过的过期或作废满 30 天就删（10-14 定）；用过的跟身份走，不删。
// 库里的 bootstrap_tokens_guard（迁移 00037）写死了同一个 30 天，改这里要另写迁移改它。
const (
	RawRetentionDays            = 31
	RollupRetentionDays         = 400
	BootstrapTokenRetentionDays = 30
	// 防御上报（用户 2026-11-09 定：主要数据永久保存，日志类留一年）：小时汇总 365 天；按天汇总 node_defense_daily 与
	// 规则历史 node_defense_rules 永久保留；批次号水位 3 天没动就清（进程早已换代，更旧的重发按年龄拒收）。
	DefenseHourlyRetentionDays    = 365
	DefenseWatermarkRetentionDays = 3
	// 认证来源回放：机房类来源最近一次出现后留 30 天，回放与启用门禁要看满 30 天的窗口。
	DefenseAuthSourceRetentionDays = 30
)

// RollupDefenseDaily 从小时汇总重算昨天与今天（UTC）的按天汇总；更早的天小时数据不会再变，不重算。返回写了几行。
// 每小时跑一次（task 的 node:defense_daily），漏跑几次也只是晚一点，任何一次都能补齐这两天。
func (s *Service) RollupDefenseDaily(ctx context.Context) (int64, error) {
	now := s.now().UTC()
	return s.repo.RollupDefenseDaily(ctx, now.AddDate(0, 0, -1), now.Add(time.Hour))
}

// RetentionTables 是保留期清理的表名，定时任务按这个顺序逐表清。
var RetentionTables = []string{"node_traffic_reports", "node_metrics", "node_alive_ips", "node_traffic_hourly", "node_user_traffic_hourly", "bootstrap_tokens",
	"node_defense_watermarks", "node_defense_hourly", "node_defense_auth_sources", "node_usage_daily"}

// PurgeRetention 删 table 里过了保留期的一批（最多 batch 行），返回删除行数；table 不在 RetentionTables 里返回错误。
func (s *Service) PurgeRetention(ctx context.Context, table string, now time.Time, batch int) (int64, error) {
	var before time.Time
	switch table {
	case "node_traffic_reports", "node_metrics", "node_alive_ips":
		before = now.AddDate(0, 0, -RawRetentionDays)
	case "node_traffic_hourly", "node_user_traffic_hourly":
		before = now.AddDate(0, 0, -RollupRetentionDays)
	case "node_defense_watermarks":
		before = now.AddDate(0, 0, -DefenseWatermarkRetentionDays)
	case "node_defense_hourly":
		before = now.AddDate(0, 0, -DefenseHourlyRetentionDays)
	case "node_defense_auth_sources":
		before = now.AddDate(0, 0, -DefenseAuthSourceRetentionDays)
	case "node_usage_daily":
		before = now.AddDate(0, 0, -UsageRetentionDays)
	case "bootstrap_tokens":
		// 截止时刻在库里按 now() 算（与触发器同一个时钟），见 repo.PurgeBootstrapTokens
	default:
		return 0, fmt.Errorf("未知的保留期清理表: %s", table)
	}

	switch table {
	case "node_traffic_reports":
		return s.repo.PurgeTrafficReports(ctx, before, batch)
	case "node_metrics":
		return s.repo.PurgeMetrics(ctx, before, batch)
	case "node_alive_ips":
		return s.repo.PurgeAliveIPs(ctx, before, batch)
	case "node_traffic_hourly":
		return s.repo.PurgeTrafficHourly(ctx, before, batch)
	case "node_user_traffic_hourly":
		return s.repo.PurgeUserTrafficHourly(ctx, before, batch)
	case "node_defense_watermarks":
		return s.repo.PurgeDefenseWatermarks(ctx, before, batch)
	case "node_defense_hourly":
		return s.repo.PurgeDefenseHourly(ctx, before, batch)
	case "node_defense_auth_sources":
		return s.repo.PurgeAuthSources(ctx, before, batch)
	case "node_usage_daily":
		return s.repo.PurgeUsageDaily(ctx, before, batch)
	case "bootstrap_tokens":
		return s.repo.PurgeBootstrapTokens(ctx, BootstrapTokenRetentionDays, batch)
	default:
		return 0, fmt.Errorf("未知的保留期清理表: %s", table)
	}
}
