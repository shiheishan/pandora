package repo

// 看板用的流量聚合：只读两张小时汇总，不扫原始条目。

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// NodeTrafficBucketRow 是一个节点在一个时间桶里的流量；At 是桶起点的当地时间（不带时区，只用年月日时）。
type NodeTrafficBucketRow struct {
	NodeID   uuid.UUID `gorm:"column:node_id"`
	At       time.Time `gorm:"column:at"`
	Upload   int64     `gorm:"column:upload"`
	Download int64     `gorm:"column:download"`
}

// NodeTrafficBuckets 一条 SQL 把 hour_start 落在 [from, to) 的节点流量按（节点, 桶）汇总；桶按时区 tz 的当地时间切，
// unit 是 hour / day / month。给了 nodeID 只看这一个节点（走主键），否则走 hour_start 索引。合计为 0 的桶不返回。
func (r *Repo) NodeTrafficBuckets(ctx context.Context, from, to time.Time, unit, tz string, nodeID *uuid.UUID) ([]NodeTrafficBucketRow, error) {
	q := `SELECT node_id, date_trunc(?, hour_start AT TIME ZONE ?) AS at,
	       sum(upload_bytes)::bigint AS upload, sum(download_bytes)::bigint AS download
	  FROM node_traffic_hourly
	 WHERE hour_start >= ? AND hour_start < ?`
	args := []any{unit, tz, from, to}
	if nodeID != nil {
		q += ` AND node_id = ?`
		args = append(args, *nodeID)
	}
	var out []NodeTrafficBucketRow
	err := r.d.Conn(ctx).Raw(q+` GROUP BY 1, 2 HAVING sum(upload_bytes + download_bytes) > 0`, args...).Scan(&out).Error
	return out, err
}

// OldestNodeTrafficHour 是节点小时汇总里最早的桶起点，给了 nodeID 只看这一个节点；没有行时 ok=false。
func (r *Repo) OldestNodeTrafficHour(ctx context.Context, nodeID *uuid.UUID) (time.Time, bool, error) {
	q, args := `SELECT min(hour_start) AS oldest FROM node_traffic_hourly`, []any{}
	if nodeID != nil {
		q, args = q+` WHERE node_id = ?`, append(args, *nodeID)
	}
	var row struct{ Oldest *time.Time }
	if err := r.d.Conn(ctx).Raw(q, args...).Scan(&row).Error; err != nil || row.Oldest == nil {
		return time.Time{}, false, err
	}
	return *row.Oldest, true, nil
}

// TrafficBySubscriptionRow 是窗口内按订阅汇总的入账流量一行。
type TrafficBySubscriptionRow struct {
	SubscriptionID uuid.UUID `gorm:"column:subscription_id"`
	Upload         int64     `gorm:"column:upload"`
	Download       int64     `gorm:"column:download"`
}

// OldestUserTrafficHour 是节点 × 订阅流量里最早的桶起点（走主键的首列）；表空时 ok=false。
func (r *Repo) OldestUserTrafficHour(ctx context.Context) (time.Time, bool, error) {
	// 扫进带指针字段的结构体：表空时 min 是 NULL，直接扫进 *time.Time 会报错（GORM 不给单列目标留 NULL）。
	var row struct{ Oldest *time.Time }
	if err := r.d.Conn(ctx).Raw(`SELECT min(hour_start) AS oldest FROM node_user_traffic_hourly`).Scan(&row).Error; err != nil || row.Oldest == nil {
		return time.Time{}, false, err
	}
	return *row.Oldest, true, nil
}

// TrafficBySubscription 一条 SQL 汇总 hour_start 落在 [from, to) 的订阅流量（仅合计 > 0）。
func (r *Repo) TrafficBySubscription(ctx context.Context, from, to time.Time) ([]TrafficBySubscriptionRow, error) {
	var out []TrafficBySubscriptionRow
	err := r.d.Conn(ctx).Raw(`
SELECT subscription_id,
       sum(upload_bytes)::bigint AS upload, sum(download_bytes)::bigint AS download
  FROM node_user_traffic_hourly
 WHERE hour_start >= ? AND hour_start < ?
 GROUP BY subscription_id
HAVING sum(upload_bytes + download_bytes) > 0`, from, to).Scan(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

// NodeTrafficRow 是一个节点在窗口内的上下行合计。
type NodeTrafficRow struct {
	NodeID uuid.UUID `gorm:"column:node_id"`
	Bytes  int64     `gorm:"column:bytes"`
}

// NodeTrafficSince 一条 SQL 取这些节点桶起点不早于 since 的上下行合计，只读 node_traffic_hourly（走主键 (node_id, hour_start)）；
// 没有行的节点不在结果里。合计饱和到 int64 上限。
func (r *Repo) NodeTrafficSince(ctx context.Context, nodeIDs []uuid.UUID, since time.Time) ([]NodeTrafficRow, error) {
	var out []NodeTrafficRow
	err := r.d.Conn(ctx).Raw(`SELECT node_id, LEAST(sum(upload_bytes::numeric + download_bytes), 9223372036854775807)::bigint AS bytes
  FROM node_traffic_hourly WHERE node_id IN ? AND hour_start >= ? GROUP BY node_id`, nodeIDs, since).Scan(&out).Error
	return out, err
}
