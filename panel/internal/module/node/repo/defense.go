package repo

// 节点防御层上报的入库与保留期清理（迁移 00071_node_defense.sql）。

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// DefenseBatch 标识一份已收的报告：同一 (服务器, boot_id, batch_seq) 只入账一次。
type DefenseBatch struct {
	ServerID   uuid.UUID
	BootID     string
	BatchSeq   int64
	ReceivedAt time.Time
}

// DefenseEventRow 是一批里一个 (来源, 场景, 入站) 的汇总（JSON 标签给 jsonb_to_recordset 用）。
type DefenseEventRow struct {
	Source        string    `json:"source"`
	Scenario      int16     `json:"scenario"`
	Inbound       string    `json:"inbound"`
	Count         int32     `json:"count"`
	FirstAt       time.Time `json:"first_at"`
	LastAt        time.Time `json:"last_at"`
	Level         int16     `json:"level"`
	Authenticated bool      `json:"authenticated"`
	ObserveOnly   bool      `json:"observe_only"`
	// 源端口规律摘要（迁移 00076）：只进小时汇总，原始行不存。
	PortPairs int32 `json:"port_pairs"`
	PortSame  int32 `json:"port_same"`
	PortSeq   int32 `json:"port_seq"`
}

// DefenseStatusRow 是一台服务器最近一份报告带来的统计。
type DefenseStatusRow struct {
	ServerID            uuid.UUID
	BootID              string
	ReportedAt          time.Time
	Mode                string
	TrackedSources      int32
	ThrottledHandshakes int64
	RefusedFallbacks    int64
	Tarpitted           int64
	UDPObserved         int64
	WouldDegrade        int64
	WouldTarpit         int64
	DegradedEvents      int64
	Panics              int64
	Tripped             bool
	DroppedBuckets      int64
	EffectiveLevels     string
	AppliedRevision     int64
	RulesSeq            int64
	RulesActive         int32
	RulesRejected       int64
	BreakerTrips        int64
	RuleDrops           int64
	WouldRuleDrop       int64
	GreyApplied         int64
	WouldGrey           int64
	KernelFW            string
	KernelFWScanFlags   int64
}

// InsertDefenseBatch 在调用方的事务里登记批次。批次已存在（重发）返回 false，调用方不再入账。
func (r *Repo) InsertDefenseBatch(ctx context.Context, b DefenseBatch) (bool, error) {
	res := r.d.Conn(ctx).Exec(`
		INSERT INTO node_defense_batches (server_id, boot_id, batch_seq, received_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (server_id, boot_id, batch_seq) DO NOTHING`,
		b.ServerID, b.BootID, b.BatchSeq, b.ReceivedAt)
	return res.RowsAffected == 1, res.Error
}

// InsertDefenseEvents 写原始汇总行并累加小时汇总，都在调用方的事务里。rows 里 (来源, 场景, 入站) 不得重复（调用方已合并）。
// 小时汇总按行的 last_at 落小时；一条 INSERT … ON CONFLICT 不能两次碰同一行，所以先在库里按 (小时, 来源, 场景) 聚合。
func (r *Repo) InsertDefenseEvents(ctx context.Context, b DefenseBatch, rows []DefenseEventRow) error {
	if len(rows) == 0 {
		return nil
	}
	j, err := jsonArray(rows)
	if err != nil {
		return err
	}
	if err := r.d.Conn(ctx).Exec(`
		INSERT INTO node_defense_events
		  (server_id, boot_id, batch_seq, source, scenario, inbound, event_count, first_at, last_at, level, authenticated, observe_only, received_at)
		SELECT ?::uuid, ?::text, ?::bigint, c.source::inet, c.scenario, c.inbound, c.count, c.first_at, c.last_at, c.level, c.authenticated, c.observe_only, ?::timestamptz
		  FROM jsonb_to_recordset(?::jsonb)
		       AS c(source text, scenario smallint, inbound text, count integer, first_at timestamptz, last_at timestamptz,
		            level smallint, authenticated boolean, observe_only boolean)`,
		b.ServerID, b.BootID, b.BatchSeq, b.ReceivedAt, j).Error; err != nil {
		return err
	}
	return r.d.Conn(ctx).Exec(`
		INSERT INTO node_defense_hourly AS h (hour_start, server_id, source, scenario, event_count, max_level, authenticated, observe_only,
		                                      port_pairs, port_same, port_seq)
		SELECT date_trunc('hour', c.last_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC', ?::uuid, c.source::inet, c.scenario,
		       sum(c.count)::bigint, max(c.level), bool_or(c.authenticated), bool_and(c.observe_only),
		       sum(c.port_pairs)::bigint, sum(c.port_same)::bigint, sum(c.port_seq)::bigint
		  FROM jsonb_to_recordset(?::jsonb)
		       AS c(source text, scenario smallint, count integer, last_at timestamptz, level smallint, authenticated boolean, observe_only boolean,
		            port_pairs integer, port_same integer, port_seq integer)
		 GROUP BY 1, 3, 4
		 ORDER BY 1, 3, 4
		ON CONFLICT (hour_start, server_id, source, scenario) DO UPDATE
		   SET port_pairs    = h.port_pairs + EXCLUDED.port_pairs,
		       port_same     = h.port_same + EXCLUDED.port_same,
		       port_seq      = h.port_seq + EXCLUDED.port_seq,
		       event_count   = h.event_count + EXCLUDED.event_count,
		       max_level     = GREATEST(h.max_level, EXCLUDED.max_level),
		       authenticated = h.authenticated OR EXCLUDED.authenticated,
		       observe_only  = h.observe_only AND EXCLUDED.observe_only`,
		b.ServerID, j).Error
}

// UpsertDefenseStatus 记这台服务器最近一份报告的统计；比库里更旧的报告（reported_at 更早）不覆盖。
func (r *Repo) UpsertDefenseStatus(ctx context.Context, s DefenseStatusRow) error {
	return r.d.Conn(ctx).Exec(`
		INSERT INTO node_defense_status AS d
		  (server_id, boot_id, reported_at, mode, tracked_sources, throttled_handshakes, refused_fallbacks, tarpitted, udp_observed,
		   would_degrade, would_tarpit, degraded_events, panics, tripped, dropped_buckets, effective_levels, applied_revision,
		   rules_seq, rules_active, rules_rejected, breaker_trips, rule_drops, would_rule_drop, grey_applied, would_grey,
		   kernel_fw, kernel_fw_scan_flags)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (server_id) DO UPDATE SET
		  boot_id = EXCLUDED.boot_id, reported_at = EXCLUDED.reported_at, mode = EXCLUDED.mode,
		  tracked_sources = EXCLUDED.tracked_sources, throttled_handshakes = EXCLUDED.throttled_handshakes,
		  refused_fallbacks = EXCLUDED.refused_fallbacks, tarpitted = EXCLUDED.tarpitted, udp_observed = EXCLUDED.udp_observed,
		  would_degrade = EXCLUDED.would_degrade, would_tarpit = EXCLUDED.would_tarpit, degraded_events = EXCLUDED.degraded_events,
		  panics = EXCLUDED.panics, tripped = EXCLUDED.tripped,
		  effective_levels = EXCLUDED.effective_levels, applied_revision = EXCLUDED.applied_revision,
		  rules_seq = EXCLUDED.rules_seq, rules_active = EXCLUDED.rules_active, rules_rejected = EXCLUDED.rules_rejected,
		  breaker_trips = EXCLUDED.breaker_trips, rule_drops = EXCLUDED.rule_drops, would_rule_drop = EXCLUDED.would_rule_drop,
		  grey_applied = EXCLUDED.grey_applied, would_grey = EXCLUDED.would_grey,
		  kernel_fw = EXCLUDED.kernel_fw, kernel_fw_scan_flags = EXCLUDED.kernel_fw_scan_flags,
		  dropped_buckets = CASE WHEN d.boot_id = EXCLUDED.boot_id THEN d.dropped_buckets + EXCLUDED.dropped_buckets ELSE EXCLUDED.dropped_buckets END
		 WHERE d.reported_at <= EXCLUDED.reported_at`,
		s.ServerID, s.BootID, s.ReportedAt, s.Mode, s.TrackedSources, s.ThrottledHandshakes, s.RefusedFallbacks, s.Tarpitted,
		s.UDPObserved, s.WouldDegrade, s.WouldTarpit, s.DegradedEvents, s.Panics, s.Tripped, s.DroppedBuckets,
		s.EffectiveLevels, s.AppliedRevision,
		s.RulesSeq, s.RulesActive, s.RulesRejected, s.BreakerTrips, s.RuleDrops, s.WouldRuleDrop, s.GreyApplied, s.WouldGrey,
		s.KernelFW, s.KernelFWScanFlags).Error
}

// PurgeDefenseEvents 删一批 received_at 早于 before 的原始汇总行（最多 batch 行）。
func (r *Repo) PurgeDefenseEvents(ctx context.Context, before time.Time, batch int) (int64, error) {
	res := r.d.Conn(ctx).Exec(`
		DELETE FROM node_defense_events e
		 USING (SELECT server_id, boot_id, batch_seq, source, scenario, inbound
		          FROM node_defense_events
		         WHERE received_at < ?
		         ORDER BY received_at
		         LIMIT ?) d
		 WHERE e.server_id = d.server_id AND e.boot_id = d.boot_id AND e.batch_seq = d.batch_seq
		   AND e.source = d.source AND e.scenario = d.scenario AND e.inbound = d.inbound`,
		before, batch)
	return res.RowsAffected, res.Error
}

// PurgeDefenseBatches 删一批 received_at 早于 before 的批次登记（最多 batch 行；原始行随外键级联删除，通常已被先清掉）。
func (r *Repo) PurgeDefenseBatches(ctx context.Context, before time.Time, batch int) (int64, error) {
	res := r.d.Conn(ctx).Exec(`
		DELETE FROM node_defense_batches b
		 USING (SELECT server_id, boot_id, batch_seq
		          FROM node_defense_batches
		         WHERE received_at < ?
		         ORDER BY received_at
		         LIMIT ?) d
		 WHERE b.server_id = d.server_id AND b.boot_id = d.boot_id AND b.batch_seq = d.batch_seq`,
		before, batch)
	return res.RowsAffected, res.Error
}

// PurgeDefenseHourly 删一批 hour_start 早于 before 的小时汇总行（最多 batch 行）。
func (r *Repo) PurgeDefenseHourly(ctx context.Context, before time.Time, batch int) (int64, error) {
	res := r.d.Conn(ctx).Exec(`
		DELETE FROM node_defense_hourly h
		 USING (SELECT hour_start, server_id, source, scenario
		          FROM node_defense_hourly
		         WHERE hour_start < ?
		         ORDER BY hour_start
		         LIMIT ?) d
		 WHERE h.hour_start = d.hour_start AND h.server_id = d.server_id AND h.source = d.source AND h.scenario = d.scenario`,
		before, batch)
	return res.RowsAffected, res.Error
}

// DefenseScenarioRow 是窗口内一个场景的合计。
type DefenseScenarioRow struct {
	Scenario int16 `gorm:"column:scenario"`
	Events   int64 `gorm:"column:events"`
	Sources  int64 `gorm:"column:sources"`
}

// DefenseHourRow 是窗口内一个小时的合计。
type DefenseHourRow struct {
	Hour    time.Time `gorm:"column:hour"`
	Events  int64     `gorm:"column:events"`
	Sources int64     `gorm:"column:sources"`
}

// DefenseSourceRow 是窗口内一个来源的合计。Scenarios 是场景编号数组（库里 array_agg）。
type DefenseSourceRow struct {
	Source      string    `gorm:"column:source"`
	Events      int64     `gorm:"column:events"`
	MaxLevel    int16     `gorm:"column:max_level"`
	Scenarios   string    `gorm:"column:scenarios"`
	Servers     int64     `gorm:"column:servers"`
	FirstSeen   time.Time `gorm:"column:first_seen"`
	LastSeen    time.Time `gorm:"column:last_seen"`
	ObserveOnly bool      `gorm:"column:observe_only"`
}

// DefenseTotalsRow 是窗口内的总量。已认证来源（节点上认证成功过的，多半是真用户）单独计，不进来源排行。
type DefenseTotalsRow struct {
	Events               int64 `gorm:"column:events"`
	Sources              int64 `gorm:"column:sources"`
	AuthenticatedEvents  int64 `gorm:"column:authenticated_events"`
	AuthenticatedSources int64 `gorm:"column:authenticated_sources"`
	ObserveOnlyEvents    int64 `gorm:"column:observe_only_events"`
	Level1               int64 `gorm:"column:level1"`
	Level2               int64 `gorm:"column:level2"`
	Level3               int64 `gorm:"column:level3"`
}

// DefenseServerRow 是一台服务器最近一份报告的状态。
type DefenseServerRow struct {
	ServerID            uuid.UUID `gorm:"column:server_id"`
	ServerName          string    `gorm:"column:server_name"`
	BootID              string    `gorm:"column:boot_id"`
	ReportedAt          time.Time `gorm:"column:reported_at"`
	Mode                string    `gorm:"column:mode"`
	TrackedSources      int64     `gorm:"column:tracked_sources"`
	ThrottledHandshakes int64     `gorm:"column:throttled_handshakes"`
	RefusedFallbacks    int64     `gorm:"column:refused_fallbacks"`
	Tarpitted           int64     `gorm:"column:tarpitted"`
	UDPObserved         int64     `gorm:"column:udp_observed"`
	WouldDegrade        int64     `gorm:"column:would_degrade"`
	WouldTarpit         int64     `gorm:"column:would_tarpit"`
	DegradedEvents      int64     `gorm:"column:degraded_events"`
	Panics              int64     `gorm:"column:panics"`
	Tripped             bool      `gorm:"column:tripped"`
	DroppedBuckets      int64     `gorm:"column:dropped_buckets"`
	EffectiveLevels     string    `gorm:"column:effective_levels"`
	AppliedRevision     int64     `gorm:"column:applied_revision"`
	RulesSeq            int64     `gorm:"column:rules_seq"`
	RulesActive         int32     `gorm:"column:rules_active"`
	RulesRejected       int64     `gorm:"column:rules_rejected"`
	BreakerTrips        int64     `gorm:"column:breaker_trips"`
	RuleDrops           int64     `gorm:"column:rule_drops"`
	WouldRuleDrop       int64     `gorm:"column:would_rule_drop"`
	GreyApplied         int64     `gorm:"column:grey_applied"`
	WouldGrey           int64     `gorm:"column:would_grey"`
	KernelFW            string    `gorm:"column:kernel_fw"`
	KernelFWScanFlags   int64     `gorm:"column:kernel_fw_scan_flags"`
}

// DefenseOverview 是总览页要的全部读数。
type DefenseOverview struct {
	Totals    DefenseTotalsRow
	Scenarios []DefenseScenarioRow
	Hours     []DefenseHourRow
	Sources   []DefenseSourceRow
	Servers   []DefenseServerRow
}

// DefenseOverviewSince 读 since 之后的防御总览。topN 限来源排行条数。
// 来源排行不含「窗口内任何时候认证成功过」的来源：这些多半是真用户，原始地址不在总览里列出。
func (r *Repo) DefenseOverviewSince(ctx context.Context, since time.Time, topN int) (DefenseOverview, error) {
	var out DefenseOverview
	c := r.d.Conn(ctx)
	if err := c.Raw(`
		WITH per AS (
		  SELECT source, sum(event_count) AS events, max(max_level) AS lvl, bool_or(authenticated) AS auth,
		         sum(event_count) FILTER (WHERE observe_only) AS obs
		    FROM node_defense_hourly WHERE hour_start >= ? GROUP BY source
		)
		SELECT coalesce(sum(events), 0)::bigint AS events,
		       count(*)::bigint AS sources,
		       coalesce(sum(events) FILTER (WHERE auth), 0)::bigint AS authenticated_events,
		       (count(*) FILTER (WHERE auth))::bigint AS authenticated_sources,
		       coalesce(sum(obs), 0)::bigint AS observe_only_events,
		       (count(*) FILTER (WHERE NOT auth AND lvl = 1))::bigint AS level1,
		       (count(*) FILTER (WHERE NOT auth AND lvl = 2))::bigint AS level2,
		       (count(*) FILTER (WHERE NOT auth AND lvl >= 3))::bigint AS level3
		  FROM per`, since).Scan(&out.Totals).Error; err != nil {
		return out, err
	}
	if err := c.Raw(`
		SELECT scenario, sum(event_count)::bigint AS events, count(DISTINCT source)::bigint AS sources
		  FROM node_defense_hourly WHERE hour_start >= ? GROUP BY scenario ORDER BY events DESC, scenario`, since).Scan(&out.Scenarios).Error; err != nil {
		return out, err
	}
	if err := c.Raw(`
		SELECT hour_start AS hour, sum(event_count)::bigint AS events, count(DISTINCT source)::bigint AS sources
		  FROM node_defense_hourly WHERE hour_start >= ? GROUP BY hour_start ORDER BY hour_start`, since).Scan(&out.Hours).Error; err != nil {
		return out, err
	}
	if err := c.Raw(`
		SELECT host(source) AS source, sum(event_count)::bigint AS events, max(max_level) AS max_level,
		       array_to_string(array_agg(DISTINCT scenario ORDER BY scenario), ',') AS scenarios,
		       count(DISTINCT server_id)::bigint AS servers, min(hour_start) AS first_seen, max(hour_start) AS last_seen,
		       bool_and(observe_only) AS observe_only
		  FROM node_defense_hourly WHERE hour_start >= ?
		 GROUP BY source
		HAVING NOT bool_or(authenticated)
		 ORDER BY events DESC, source
		 LIMIT ?`, since, topN).Scan(&out.Sources).Error; err != nil {
		return out, err
	}
	if err := c.Raw(`
		SELECT d.server_id, s.name AS server_name, d.reported_at, d.mode, d.tracked_sources, d.throttled_handshakes, d.refused_fallbacks,
		       d.tarpitted, d.udp_observed, d.would_degrade, d.would_tarpit, d.degraded_events, d.panics, d.tripped, d.dropped_buckets,
		       d.effective_levels, d.applied_revision,
		       d.rules_seq, d.rules_active, d.rules_rejected, d.breaker_trips, d.rule_drops, d.would_rule_drop, d.grey_applied, d.would_grey,
		       d.kernel_fw, d.kernel_fw_scan_flags
		  FROM node_defense_status d JOIN servers s ON s.id = d.server_id
		 ORDER BY s.name, d.server_id`).Scan(&out.Servers).Error; err != nil {
		return out, err
	}
	return out, nil
}
