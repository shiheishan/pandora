// Package repo 是 access 模块唯一使用 GORM 的数据访问层：节点访问留证的窗口、日汇总、缺口与记录器健康。
package repo

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/db"
)

// Repo 是 access 相关表的访问入口。
type Repo struct{ d *db.DB }

// New 构造 Repo。
func New(d *db.DB) *Repo { return &Repo{d: d} }

// DailyRow 是写入日汇总的一行（调用方已按键合并，同一键不重复）。
type DailyRow struct {
	NodeUID int64     `json:"node_uid"`
	Day     string    `json:"day"` // UTC 日期 YYYY-MM-DD
	Src     string    `json:"src"`
	Inbound string    `json:"inbound"`
	Dst     string    `json:"dst"`
	Port    int       `json:"port"`
	Network string    `json:"network"`
	Conns   int64     `json:"conns"`
	Fail    int64     `json:"fail"`
	FirstAt time.Time `json:"first_at"`
	LastAt  time.Time `json:"last_at"`
	// Minutes 是当天活跃分钟的位图，360 个十六进制字符（180 字节，高位在前，第 0 位是 UTC 0 点那一分钟）
	Minutes string `json:"minutes"`
}

// GapRow 是一条缺口说明。
type GapRow struct {
	Reason string
	Lost   int64
}

// StatusRow 是记录器健康的一行。
type StatusRow struct {
	ServerID       uuid.UUID
	ReportedAt     time.Time
	Queued         int64
	LostQueueFull  int64
	LostDisk       int64
	WindowsWritten int64
	WriteErrors    int64
	PendingBuckets int64
}

// InsertWindow 登记一个窗口；已登记过（节点至少一次重发）返回 false，调用方不再入账。
func (r *Repo) InsertWindow(ctx context.Context, serverID uuid.UUID, start, end, received time.Time, buckets int) (bool, error) {
	res := r.d.Conn(ctx).Exec(`
		INSERT INTO access_windows (server_id, window_start, window_end, buckets, received_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (server_id, window_start, window_end) DO NOTHING`,
		serverID, start, end, buckets, received)
	return res.RowsAffected == 1, res.Error
}

// UpsertDaily 把行累加进日汇总：连接数、失败数相加，首末时间取更早、更晚。
func (r *Repo) UpsertDaily(ctx context.Context, serverID uuid.UUID, rows []DailyRow) error {
	if len(rows) == 0 {
		return nil
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return r.d.Conn(ctx).Exec(`
		INSERT INTO access_daily (server_id, node_uid, day, src, inbound, dst, port, network, conns, fail, first_at, last_at, minutes)
		SELECT ?::uuid, c.node_uid, c.day::date, c.src::inet, c.inbound, c.dst, c.port, c.network, c.conns, c.fail, c.first_at, c.last_at, ('x' || c.minutes)::bit(1440)
		FROM jsonb_to_recordset(?::jsonb) AS c(node_uid bigint, day text, src text, inbound text, dst text, port int, network text,
		                                       conns bigint, fail bigint, first_at timestamptz, last_at timestamptz, minutes text)
		ON CONFLICT (server_id, node_uid, day, src, inbound, dst, port, network) DO UPDATE SET
		  conns    = access_daily.conns + EXCLUDED.conns,
		  fail     = access_daily.fail + EXCLUDED.fail,
		  first_at = LEAST(access_daily.first_at, EXCLUDED.first_at),
		  last_at  = GREATEST(access_daily.last_at, EXCLUDED.last_at),
		  minutes  = access_daily.minutes | EXCLUDED.minutes`,
		serverID, string(raw)).Error
}

// InsertGaps 写窗口的缺口说明；同一 (窗口, 原因) 已有就不动。
func (r *Repo) InsertGaps(ctx context.Context, serverID uuid.UUID, start, end time.Time, gaps []GapRow) error {
	for _, g := range gaps {
		if err := r.d.Conn(ctx).Exec(`
			INSERT INTO access_gaps (server_id, window_start, window_end, reason, lost)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (server_id, window_start, window_end, reason) DO NOTHING`,
			serverID, start, end, g.Reason, g.Lost).Error; err != nil {
			return err
		}
	}
	return nil
}

// UpsertStatus 记下这台服务器最近一份报告带来的记录器健康数。
func (r *Repo) UpsertStatus(ctx context.Context, s StatusRow) error {
	return r.d.Conn(ctx).Exec(`
		INSERT INTO access_status (server_id, reported_at, queued, lost_queue_full, lost_disk, windows_written, write_errors, pending_buckets)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (server_id) DO UPDATE SET
		  reported_at = EXCLUDED.reported_at, queued = EXCLUDED.queued, lost_queue_full = EXCLUDED.lost_queue_full,
		  lost_disk = EXCLUDED.lost_disk, windows_written = EXCLUDED.windows_written,
		  write_errors = EXCLUDED.write_errors, pending_buckets = EXCLUDED.pending_buckets`,
		s.ServerID, s.ReportedAt, s.Queued, s.LostQueueFull, s.LostDisk, s.WindowsWritten, s.WriteErrors, s.PendingBuckets).Error
}

// StatusRows 读全部服务器最近一份报告带来的记录器健康数（每台服务器一行，数据量等于装了留证的服务器数）。
func (r *Repo) StatusRows(ctx context.Context) ([]StatusRow, error) {
	var out []StatusRow
	err := r.d.Conn(ctx).Raw(`
		SELECT server_id, reported_at, queued, lost_queue_full, lost_disk, windows_written, write_errors, pending_buckets
		  FROM access_status`).Scan(&out).Error
	return out, err
}
