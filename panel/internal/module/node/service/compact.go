package service

// 历史数据的分级压缩（用户 2026-11-10 定：保留期不变，越旧压得越狠，不漏关键信息）。保留期清理在 retention.go。

import (
	"context"
	"time"
)

// 各层的年龄下限。指标与留档的下限在库函数里另有一道（迁移 00142 的 thin_node_metrics、trim_node_traffic_reports），
// 这里传得更早也只会被收回去；改这里的数要同时改库函数。
const (
	// MetricsRawDays 天以内的指标点原样留着（产品读最近 24 小时），之后按 5 分钟一桶降采样。
	MetricsRawDays = 2
	// MetricsFineDays 天以后按 1 小时一桶。
	MetricsFineDays = 7
	// ReportDetailDays 天以后，没有问题的流量上报清空条目原文。
	ReportDetailDays = 3
	// UserHourlyDetailDays 天以后，节点 × 订阅的小时汇总按北京时间并成每天一行。
	// 按小时读它的最远是流量排行（30 天区间 + 快照最早 31 天前 = 61 天），再往前只有按北京时间分天的读取，合并后结果不变。
	UserHourlyDetailDays = 63

	compactTrimBatch = 5000
	// metricsThinStep 是一次降采样的时间段（库函数一次最多 1 天；取 6 小时让单条语句远低于 15 秒的语句超时）。
	metricsThinStep = 6 * time.Hour
)

// CompactResult 是一轮压缩各自处理的行数。
type CompactResult struct {
	MetricsThinned int64 // 删掉的指标点
	ReportsTrimmed int64 // 清空了条目原文的上报
	HourlyMerged   int64 // 并进日行的小时行
}

// CompactHistory 跑一轮分级压缩：指标降采样、流量留档清原文、节点 × 订阅小时汇总按日合并。
// 每一步都可以重复执行（处理过的时间段再跑一遍什么都不变），所以每天把保留期内够年龄的时间段全走一遍，漏跑的天自动补上。
// ctx 到期或出错就停在当前位置返回，已做的不回退，下一轮接着做。
func (s *Service) CompactHistory(ctx context.Context) (CompactResult, error) {
	var res CompactResult
	now := s.now().UTC()
	hour := now.Truncate(time.Hour)

	// 指标：从保留期最早的一端往近处走，7 天以前用 1 小时桶，2～7 天用 5 分钟桶。
	fineFrom := hour.AddDate(0, 0, -MetricsFineDays)
	rawFrom := hour.AddDate(0, 0, -MetricsRawDays)
	for from := hour.AddDate(0, 0, -RawRetentionDays); from.Before(rawFrom); from = from.Add(metricsThinStep) {
		tier, limit := 2, fineFrom
		if !from.Before(fineFrom) {
			tier, limit = 1, rawFrom
		}
		to := from.Add(metricsThinStep)
		if to.After(limit) {
			to = limit
		}
		n, err := s.repo.ThinMetrics(ctx, from, to, tier)
		res.MetricsThinned += n
		if err != nil {
			return res, err
		}
	}

	// 流量留档：按天给时间段，每段分批清到清不出为止。
	trimTo := now.AddDate(0, 0, -ReportDetailDays)
	for from := now.AddDate(0, 0, -RawRetentionDays); from.Before(trimTo); from = from.Add(24 * time.Hour) {
		to := from.Add(24 * time.Hour)
		if to.After(trimTo) {
			to = trimTo
		}
		for {
			n, err := s.repo.TrimTrafficReports(ctx, from, to, compactTrimBatch)
			res.ReportsTrimmed += n
			if err != nil {
				return res, err
			}
			if n < compactTrimBatch {
				break
			}
		}
	}

	// 节点 × 订阅小时汇总：整天都够年龄的北京日才合并（零点行落在 UTC 16:00）。
	lastDay := usageDay(now.AddDate(0, 0, -UserHourlyDetailDays-1))
	firstDay := usageDay(now.AddDate(0, 0, -RollupRetentionDays))
	for day := firstDay; !day.After(lastDay); day = day.AddDate(0, 0, 1) {
		start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, usageLoc)
		n, err := s.repo.RollupUserTrafficDay(ctx, start.UTC())
		res.HourlyMerged += n
		if err != nil {
			return res, err
		}
	}
	return res, nil
}
