package repo

import (
	"context"
	"time"
)

// ReportUserCountsRow 是看板用户计数查询的一行聚合结果。
type ReportUserCountsRow struct {
	Total         int64 `gorm:"column:total"`
	Active        int64 `gorm:"column:active"`
	CreatedSince  int64 `gorm:"column:created_since"`
	CreatedRecent int64 `gorm:"column:created_recent"`
}

// ReportUserCounts 一条 SQL 数出看板的用户计数。
func (r *Repo) ReportUserCounts(ctx context.Context, since, recentSince time.Time) (ReportUserCountsRow, error) {
	var out ReportUserCountsRow
	err := r.d.Conn(ctx).Raw(`
SELECT count(*) AS total,
       count(*) FILTER (WHERE status = 'active') AS active,
       count(*) FILTER (WHERE created_at >= ?) AS created_since,
       count(*) FILTER (WHERE created_at >= ?) AS created_recent
  FROM users`, since, recentSince).Scan(&out).Error
	if err != nil {
		return ReportUserCountsRow{}, mapErr(err)
	}
	return out, nil
}

// SignupWindows 数 days+1 个等长时段里走完注册入口的次数（注册会话 consumed_at 落在段里）：第 k 个时段是 (end − k 天 − window, end − k 天]，k 从 0 到 days。
// 不数 users：分销商挂靠账号、后台批量生成的账号不经注册入口、成批出现，会把基准撑高、没建的那天误报骤降。
// 注册会话只留 RetentionDays（7）天，按 created_at 清；最早一段到 end − days 天 − window，days 加 window 不能超过它。
// 表里只有 7 天的数据，直接扫，不另建索引。
func (r *Repo) SignupWindows(ctx context.Context, end time.Time, window time.Duration, days int) ([]int64, error) {
	var out []int64
	err := r.d.Conn(ctx).Raw(`
SELECT (SELECT count(*) FROM registration_sessions s
         WHERE s.consumed_at >  ?::timestamptz - k * interval '1 day' - ? * interval '1 second'
           AND s.consumed_at <= ?::timestamptz - k * interval '1 day')
  FROM generate_series(0, ?) AS k
 ORDER BY k`, end, window.Seconds(), end, days).Scan(&out).Error
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}
