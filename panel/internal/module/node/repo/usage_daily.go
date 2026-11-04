package repo

// 在线设备的每日历史（node_usage_daily）：入账、保留期清理，以及给防御画像和行为规则用的只读查询。
// 设备键只有 HMAC 摘要，查询都按摘要比对，不接触明文地址。

import (
	"context"
	"time"

	"github.com/google/uuid"
)

const dayLayout = "2006-01-02"

// UpsertUsageDaily 记一批当天的在线设备。已有行只在 last_seen_at 落后超过 refreshAfter 才刷新并让 hits 加一，
// 和 UpsertAliveIPs 同一个节奏（节点每分钟报一次，不逐次重写）。排序方式同 UpsertAliveIPs，并发上报加锁顺序一致。
func (r *Repo) UpsertUsageDaily(ctx context.Context, day, seenAt time.Time, refreshAfter time.Duration, rows []AliveRow) error {
	if len(rows) == 0 {
		return nil
	}
	j, err := jsonArray(rows)
	if err != nil {
		return err
	}
	return r.d.Conn(ctx).Exec(`
		INSERT INTO node_usage_daily AS u (day, node_id, subscription_id, ip_hash, first_seen_at, last_seen_at)
		SELECT ?::date, c.node_id, c.subscription_id, decode(c.ip_hash, 'hex'), ?::timestamptz, ?::timestamptz
		  FROM jsonb_to_recordset(?::jsonb) AS c(node_id uuid, subscription_id uuid, ip_hash text)
		 ORDER BY c.node_id, c.subscription_id, c.ip_hash
		ON CONFLICT (day, node_id, subscription_id, ip_hash)
		DO UPDATE SET last_seen_at = EXCLUDED.last_seen_at, hits = u.hits + 1
		 WHERE u.last_seen_at < ?`, day.Format(dayLayout), seenAt, seenAt, j, seenAt.Add(-refreshAfter)).Error
}

// PurgeUsageDaily 删一批 day 早于 before 的每日在线行（最多 batch 行）。
func (r *Repo) PurgeUsageDaily(ctx context.Context, before time.Time, batch int) (int64, error) {
	res := r.d.Conn(ctx).Exec(`
		DELETE FROM node_usage_daily a
		 USING (SELECT day, node_id, subscription_id, ip_hash
		          FROM node_usage_daily
		         WHERE day < ?::date
		         ORDER BY day
		         LIMIT ?) d
		 WHERE a.day = d.day AND a.node_id = d.node_id AND a.subscription_id = d.subscription_id AND a.ip_hash = d.ip_hash`,
		before.Format(dayLayout), batch)
	return res.RowsAffected, res.Error
}

// UsageHolder 是一个设备键摘要在节点上被某订阅使用的合计（近 N 天）。
type UsageHolder struct {
	SubscriptionID uuid.UUID `gorm:"column:subscription_id"`
	IPHash         string    `gorm:"column:ip_hash"`
	Nodes          int       `gorm:"column:nodes"`
	Days           int       `gorm:"column:days"`
	Hits           int       `gorm:"column:hits"`
	First          time.Time `gorm:"column:first_at"`
	Last           time.Time `gorm:"column:last_at"`
}

// UsageHoldersByHash 取一批设备键摘要（小写 hex）在 sinceDay 以来被哪些订阅用过（一条语句，走 ip_hash 索引）。
func (r *Repo) UsageHoldersByHash(ctx context.Context, hashes []string, sinceDay time.Time) ([]UsageHolder, error) {
	if len(hashes) == 0 {
		return nil, nil
	}
	j, err := jsonArray(hashes)
	if err != nil {
		return nil, err
	}
	var out []UsageHolder
	err = r.d.Conn(ctx).Raw(`
		SELECT subscription_id, encode(ip_hash, $$hex$$) AS ip_hash, count(DISTINCT node_id) AS nodes, count(DISTINCT day) AS days,
		       sum(hits)::int AS hits, min(first_seen_at) AS first_at, max(last_seen_at) AS last_at
		  FROM node_usage_daily
		 WHERE ip_hash IN (SELECT decode(h, $$hex$$) FROM jsonb_array_elements_text(?::jsonb) h) AND day >= ?::date
		 GROUP BY subscription_id, ip_hash
		 ORDER BY max(last_seen_at) DESC`, j, sinceDay.Format(dayLayout)).Scan(&out).Error
	return out, err
}

// UsageDayRow 是一个订阅集合一天的在线合计。
type UsageDayRow struct {
	Day     time.Time `gorm:"column:day"`
	Devices int       `gorm:"column:devices"`
	Nodes   int       `gorm:"column:nodes"`
}

// UsageDays 取订阅集合（一个账号可有多个订阅）sinceDay 以来每天的不同设备数与不同节点数。
func (r *Repo) UsageDays(ctx context.Context, subIDs []uuid.UUID, sinceDay time.Time) ([]UsageDayRow, error) {
	if len(subIDs) == 0 {
		return nil, nil
	}
	var out []UsageDayRow
	err := r.d.Conn(ctx).Raw(`
		SELECT day, count(DISTINCT ip_hash) AS devices, count(DISTINCT node_id) AS nodes
		  FROM node_usage_daily
		 WHERE subscription_id IN ? AND day >= ?::date
		 GROUP BY day
		 ORDER BY day`, subIDs, sinceDay.Format(dayLayout)).Scan(&out).Error
	return out, err
}

// UsageNodeRow 是订阅集合在一个节点上的合计。
type UsageNodeRow struct {
	NodeID  uuid.UUID `gorm:"column:node_id"`
	Name    string    `gorm:"column:name"`
	Devices int       `gorm:"column:devices"`
	Days    int       `gorm:"column:days"`
	Last    time.Time `gorm:"column:last_at"`
}

// UsageNodes 取订阅集合 sinceDay 以来在各节点上的不同设备数、活跃天数与最近在线。
func (r *Repo) UsageNodes(ctx context.Context, subIDs []uuid.UUID, sinceDay time.Time) ([]UsageNodeRow, error) {
	if len(subIDs) == 0 {
		return nil, nil
	}
	var out []UsageNodeRow
	err := r.d.Conn(ctx).Raw(`
		SELECT u.node_id, n.name, count(DISTINCT u.ip_hash) AS devices, count(DISTINCT u.day) AS days, max(u.last_seen_at) AS last_at
		  FROM node_usage_daily u
		  JOIN nodes n ON n.id = u.node_id
		 WHERE u.subscription_id IN ? AND u.day >= ?::date
		 GROUP BY u.node_id, n.name
		 ORDER BY max(u.last_seen_at) DESC`, subIDs, sinceDay.Format(dayLayout)).Scan(&out).Error
	return out, err
}

// UsageTrafficRow 是订阅集合一天、一个节点的流量。
type UsageTrafficRow struct {
	Day    time.Time `gorm:"column:day"`
	NodeID uuid.UUID `gorm:"column:node_id"`
	Bytes  int64     `gorm:"column:bytes"`
}

// UsageTraffic 取订阅集合自 since 起每天每节点的实际字节（上行加下行，未乘倍率），按北京时间分天。
func (r *Repo) UsageTraffic(ctx context.Context, subIDs []uuid.UUID, since time.Time) ([]UsageTrafficRow, error) {
	if len(subIDs) == 0 {
		return nil, nil
	}
	var out []UsageTrafficRow
	err := r.d.Conn(ctx).Raw(`
		SELECT (hour_start AT TIME ZONE 'Asia/Shanghai')::date AS day, node_id, sum(upload_bytes + download_bytes)::bigint AS bytes
		  FROM node_user_traffic_hourly
		 WHERE subscription_id IN ? AND hour_start >= ?
		 GROUP BY 1, node_id
		 ORDER BY 1`, subIDs, since).Scan(&out).Error
	return out, err
}

// UsageDeviceCount 是一个订阅一天的不同设备数。
type UsageDeviceCount struct {
	SubscriptionID uuid.UUID `gorm:"column:subscription_id"`
	Day            time.Time `gorm:"column:day"`
	Devices        int       `gorm:"column:devices"`
}

// UsageDeviceCounts 取 sinceDay 以来所有订阅每天的不同设备数（只返回设备数不少于 atLeast 的天，规则作业用）。
func (r *Repo) UsageDeviceCounts(ctx context.Context, sinceDay time.Time, atLeast int) ([]UsageDeviceCount, error) {
	var out []UsageDeviceCount
	err := r.d.Conn(ctx).Raw(`
		SELECT subscription_id, day, count(DISTINCT ip_hash) AS devices
		  FROM node_usage_daily
		 WHERE day >= ?::date
		 GROUP BY subscription_id, day
		HAVING count(DISTINCT ip_hash) >= ?`, sinceDay.Format(dayLayout), atLeast).Scan(&out).Error
	return out, err
}

// UsageSharedHash 是一个被多个订阅使用的设备键摘要，展开到每个订阅一行。
type UsageSharedHash struct {
	IPHash         string    `gorm:"column:ip_hash"`
	SubscriptionID uuid.UUID `gorm:"column:subscription_id"`
	Subs           int       `gorm:"column:subs"`
}

// UsageSharedHashes 取 sinceDay 以来被不少于 atLeast 个不同订阅用过的设备键摘要（规则作业用）。
func (r *Repo) UsageSharedHashes(ctx context.Context, sinceDay time.Time, atLeast int) ([]UsageSharedHash, error) {
	var out []UsageSharedHash
	err := r.d.Conn(ctx).Raw(`
		WITH shared AS (
		  SELECT ip_hash, count(DISTINCT subscription_id) AS subs
		    FROM node_usage_daily
		   WHERE day >= ?::date
		   GROUP BY ip_hash
		  HAVING count(DISTINCT subscription_id) >= ?
		)
		SELECT DISTINCT encode(u.ip_hash, $$hex$$) AS ip_hash, u.subscription_id, s.subs
		  FROM node_usage_daily u JOIN shared s USING (ip_hash)
		 WHERE u.day >= ?::date`, sinceDay.Format(dayLayout), atLeast, sinceDay.Format(dayLayout)).Scan(&out).Error
	return out, err
}

// ScannerSource 是节点防御层近 N 天看到过扫描类信号的来源（来源键：IPv4 地址或 IPv6 /64 前缀地址）。
type ScannerSource struct {
	Source    string    `gorm:"column:source"`
	Events    int64     `gorm:"column:events"`
	Scenarios string    `gorm:"column:scenarios"`
	LastSeen  time.Time `gorm:"column:last_seen"`
}

// ScannerSources 取 since 以来出现过 scenarios 里任一扫描类场景、累计事件不少于 atLeast 的来源。
// 不排除认证成功过的来源：「既扫节点又用节点」正是要找的线索。
func (r *Repo) ScannerSources(ctx context.Context, since time.Time, scenarios []int16, atLeast int, limit int) ([]ScannerSource, error) {
	var out []ScannerSource
	err := r.d.Conn(ctx).Raw(`
		SELECT host(source) AS source, sum(event_count)::bigint AS events,
		       array_to_string(array_agg(DISTINCT scenario ORDER BY scenario), $$,$$) AS scenarios,
		       max(hour_start) + interval $$1 hour$$ AS last_seen
		  FROM node_defense_hourly
		 WHERE hour_start >= ? AND scenario IN ?
		 GROUP BY host(source)
		HAVING sum(event_count) >= ?
		 ORDER BY sum(event_count) DESC
		 LIMIT ?`, since, scenarios, atLeast, limit).Scan(&out).Error
	return out, err
}
