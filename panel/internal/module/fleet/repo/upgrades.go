// 在线升级任务的读写；状态更新一律带旧状态条件，影响 0 行由 service 当作已被别处处理。
package repo

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/fleet/model"
)

// upgradeColumns 是读 server_instance_upgrades 一行的列清单（别名 u）。
const upgradeColumns = `u.id, u.server_id, u.instance_id, u.kind, u.batch_id, u.wave_index, u.target_version, u.target_serial, u.target_sha256,
 u.from_version, u.from_sha256, u.status, u.reason_code, u.detail, u.created_by,
 u.created_at, u.sent_at, u.staged_at, u.finished_at, u.deadline_at`

// ServerUpgradeInsert 是新建升级任务的一行（一台机器一行）。
type ServerUpgradeInsert struct {
	ServerID, InstanceID    uuid.UUID
	Kind                    string // upgrade（空串同 upgrade）或 revert
	BatchID                 *uuid.UUID
	WaveIndex               int16
	Status                  string // sent（空串同 sent）或 queued
	TargetVersion           string
	TargetSerial            int64
	TargetSHA256            string
	FromVersion, FromSHA256 *string
	CreatedBy               *uuid.UUID
	CreatedAt, DeadlineAt   time.Time
}

type upgradeInsertReturned struct {
	ID         uuid.UUID `gorm:"column:id"`
	InstanceID uuid.UUID `gorm:"column:instance_id"`
}

// InsertServerUpgrades 批量插入 sent 或 queued 任务，返回机器 id → 任务 id；已有未结束（含排队中）任务的机器被部分唯一索引挡下，不在返回里。
func (r *Repo) InsertServerUpgrades(ctx context.Context, rows []ServerUpgradeInsert) (map[uuid.UUID]uuid.UUID, error) {
	out := make(map[uuid.UUID]uuid.UUID)
	if len(rows) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(rows))
	args := make([]any, 0, len(rows)*14)
	for i, row := range rows {
		placeholders[i] = "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"
		kind := row.Kind
		if kind == "" {
			kind = "upgrade"
		}
		status := row.Status
		if status == "" {
			status = "sent"
		}
		args = append(args,
			row.ServerID, row.InstanceID, kind, row.BatchID, row.WaveIndex,
			row.TargetVersion, row.TargetSerial, row.TargetSHA256,
			row.FromVersion, row.FromSHA256, status, row.CreatedBy, row.CreatedAt, row.DeadlineAt,
		)
	}
	q := `INSERT INTO server_instance_upgrades
		(server_id, instance_id, kind, batch_id, wave_index, target_version, target_serial, target_sha256, from_version, from_sha256, status, created_by, created_at, deadline_at)
		VALUES ` + strings.Join(placeholders, ", ") + `
		ON CONFLICT (instance_id) WHERE status IN ('queued', 'sent', 'staged') DO NOTHING
		RETURNING id, instance_id`
	var returned []upgradeInsertReturned
	if err := r.d.Conn(ctx).Raw(q, args...).Scan(&returned).Error; err != nil {
		return nil, err
	}
	for _, row := range returned {
		out[row.InstanceID] = row.ID
	}
	return out, nil
}

// latestUpgradeOrder 定一台机器的「最近一次任务」（别名 u）：被节点以 busy 拒掉的排在后面，只有它们时才取它们。
// 旧任务超时后重发、节点还在跑旧任务时会对新任务回 busy：新任务没执行，机器的结局（成功、随后装回旧版）都回报在旧任务上，
// 最近一次要是那条 busy，旧任务的结局就看不见、Hello 对账也翻不到它。
const latestUpgradeOrder = `(u.status = 'failed' AND u.reason_code IS NOT DISTINCT FROM 'busy'), u.created_at DESC, u.id DESC`

// LatestInstanceUpgrades 取这些服务器下每台机器最近一次升级任务（latestUpgradeOrder）；ids 为空返回空。已下线机器的过滤在 service（身份归 node）。
func (r *Repo) LatestInstanceUpgrades(ctx context.Context, serverIDs []uuid.UUID) ([]model.ServerUpgrade, error) {
	if len(serverIDs) == 0 {
		return nil, nil
	}
	var rows []model.ServerUpgrade
	err := r.d.Conn(ctx).Raw(
		`SELECT DISTINCT ON (u.instance_id) `+upgradeColumns+`
		 FROM server_instance_upgrades u WHERE u.server_id IN ?
		 ORDER BY u.instance_id, `+latestUpgradeOrder, serverIDs,
	).Scan(&rows).Error
	return rows, err
}

// MarkServerUpgradeSent 记任务排进发送队列的时刻；sent_at 已有则不改。
func (r *Repo) MarkServerUpgradeSent(ctx context.Context, id uuid.UUID, at time.Time) error {
	return r.d.Conn(ctx).Exec(
		`UPDATE server_instance_upgrades SET sent_at = ? WHERE id = ? AND sent_at IS NULL`, at, id,
	).Error
}

// StageServerUpgrade 把这台机器的 sent 任务标为 staged；返回是否改到行。
func (r *Repo) StageServerUpgrade(ctx context.Context, id, serverID, instanceID uuid.UUID, at time.Time) (bool, error) {
	res := r.d.Conn(ctx).Exec(
		`UPDATE server_instance_upgrades SET status = 'staged', staged_at = ?
		 WHERE id = ? AND server_id = ? AND instance_id = ? AND status = 'sent'`, at, id, serverID, instanceID,
	)
	return res.RowsAffected > 0, res.Error
}

// FinishServerUpgrade 把这台机器的任务从 from 里的状态标为结束态；返回是否改到行及其所属 batch_id。
func (r *Repo) FinishServerUpgrade(ctx context.Context, id, serverID, instanceID uuid.UUID, from []string, to string, reason, detail *string, at time.Time) (bool, *uuid.UUID, error) {
	var rows []struct {
		ID      uuid.UUID  `gorm:"column:id"`
		BatchID *uuid.UUID `gorm:"column:batch_id"`
	}
	err := r.d.Conn(ctx).Raw(
		`UPDATE server_instance_upgrades SET status = ?, reason_code = ?, detail = ?, finished_at = ?
		 WHERE id = ? AND server_id = ? AND instance_id = ? AND status IN ?
		 RETURNING id, batch_id`,
		to, reason, detail, at, id, serverID, instanceID, from,
	).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return false, nil, err
	}
	return true, rows[0].BatchID, nil
}

// SucceedServerUpgradeBySHA 按这台机器自报的摘要把它目标一致的任务标为 succeeded：未结束的，或这台机器最近一次已超时的
// （节点慢、worker 积压时面板先判了超时，随后新进程才连上）；历史上更早的超时不翻。「最近一次」同 latestUpgradeOrder。返回是否改到行。
func (r *Repo) SucceedServerUpgradeBySHA(ctx context.Context, serverID, instanceID uuid.UUID, sha string, at time.Time) (bool, error) {
	res := r.d.Conn(ctx).Exec(
		`UPDATE server_instance_upgrades SET status = 'succeeded', reason_code = NULL, detail = NULL, finished_at = ?
		 WHERE server_id = ? AND instance_id = ? AND target_sha256 = ?
		   AND (status IN ('sent', 'staged')
		        OR (status = 'timed_out' AND id = (
		              SELECT id FROM server_instance_upgrades u WHERE u.instance_id = ? ORDER BY `+latestUpgradeOrder+` LIMIT 1)))`,
		at, serverID, instanceID, sha, instanceID,
	)
	return res.RowsAffected > 0, res.Error
}

// TimeoutServerUpgrades 把过了 deadline 的未结束（仅 sent/staged，queued 不参与超时）任务标为 timed_out；
// 同条 SQL 顺带探测是否存在排队中的滚动批次（hasQueued），没有排队批次时巡检只需这一条 SQL。
func (r *Repo) TimeoutServerUpgrades(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, bool, error) {
	var rows []struct {
		ServerID  *uuid.UUID `gorm:"column:server_id"`
		HasQueued bool       `gorm:"column:has_queued"`
	}
	err := r.d.Conn(ctx).Raw(`
		WITH timed_out AS (
			UPDATE server_instance_upgrades SET status = 'timed_out', finished_at = ?
			WHERE id IN (
				SELECT id FROM server_instance_upgrades
				WHERE status IN ('sent', 'staged') AND deadline_at < ?
				ORDER BY deadline_at LIMIT ? FOR UPDATE SKIP LOCKED
			) AND status IN ('sent', 'staged')
			RETURNING server_id
		),
		q AS (
			SELECT EXISTS (
				SELECT 1 FROM server_instance_upgrades WHERE batch_id IS NOT NULL AND status = 'queued'
			) AS has_queued
		)
		SELECT t.server_id, q.has_queued
		  FROM q
		  LEFT JOIN timed_out t ON true`, now, now, limit).Scan(&rows).Error
	if err != nil {
		return nil, false, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	hasQueued := false
	for _, row := range rows {
		if row.HasQueued {
			hasQueued = true
		}
		if row.ServerID != nil {
			ids = append(ids, *row.ServerID)
		}
	}
	return ids, hasQueued, nil
}

// AbortFailedUpgradeBatches 对前序波次出现 failed（不含下发时断线的 not_connected）、rolled_back 或 timed_out 的批次，
// 把同 batch_id 下仍处于 queued 的后续波次原子终结为 cancelled（reason_code = 'batch_aborted'）；返回涉及的 server_id。
func (r *Repo) AbortFailedUpgradeBatches(ctx context.Context, now time.Time) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.d.Conn(ctx).Raw(`
		WITH triggered AS (
			SELECT DISTINCT ON (f.batch_id)
			       f.batch_id,
			       f.status AS trig_status,
			       coalesce(f.reason_code, f.status) AS trig_reason
			  FROM server_instance_upgrades f
			 WHERE f.batch_id IS NOT NULL
			   AND (f.status IN ('rolled_back', 'timed_out')
			        OR (f.status = 'failed' AND f.reason_code IS DISTINCT FROM 'not_connected'))
			   AND EXISTS (
			       SELECT 1 FROM server_instance_upgrades q
			        WHERE q.batch_id = f.batch_id AND q.status = 'queued'
			   )
			 ORDER BY f.batch_id, f.finished_at DESC NULLS LAST, f.id DESC
		)
		UPDATE server_instance_upgrades u
		   SET status = 'cancelled',
		       reason_code = 'batch_aborted',
		       detail = left('前序波次未通过：' || t.trig_status || ' (' || t.trig_reason || ')', 1024),
		       finished_at = ?
		  FROM triggered t
		 WHERE u.batch_id = t.batch_id
		   AND u.status = 'queued'
		 RETURNING u.server_id`, now).Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	if ids == nil {
		return []uuid.UUID{}, nil
	}
	return ids, nil
}

// CancelQueuedUpgrades 手动停止排队待发的升级任务：batchID 非空时只停该批次，为空时停全部 queued 任务；返回被取消行所属的 server_id（按被取消行数逐条返回）。
func (r *Repo) CancelQueuedUpgrades(ctx context.Context, batchID *uuid.UUID, reason string, now time.Time) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	q := `UPDATE server_instance_upgrades
		SET status = 'cancelled', reason_code = ?, finished_at = ?
		WHERE status = 'queued'`
	args := []any{reason, now}
	if batchID != nil {
		q += ` AND batch_id = ?`
		args = append(args, *batchID)
	}
	q += ` RETURNING server_id`
	if err := r.d.Conn(ctx).Raw(q, args...).Scan(&ids).Error; err != nil {
		return nil, err
	}
	if ids == nil {
		return []uuid.UUID{}, nil
	}
	return ids, nil
}

// HasQueuedUpgrades 利用部分索引快速判断是否存在排队待发的滚动升级批次。
func (r *Repo) HasQueuedUpgrades(ctx context.Context) (bool, error) {
	var row struct {
		Present bool `gorm:"column:present"`
	}
	err := r.d.Conn(ctx).Raw(
		`SELECT EXISTS (SELECT 1 FROM server_instance_upgrades WHERE batch_id IS NOT NULL AND status = 'queued') AS present`,
	).Scan(&row).Error
	return row.Present, err
}

// UnverifiedCanaryCandidate 是尚未有任何机器验证成功（0 succeeded、0 在途、0 熔断失败）的批次中仍处于 queued 的候选服务器。
type UnverifiedCanaryCandidate struct {
	BatchID  uuid.UUID `gorm:"column:batch_id"`
	ServerID uuid.UUID `gorm:"column:server_id"`
	MinWave  int16     `gorm:"column:min_wave"`
}

// UnverifiedCanaryCandidates 列出金丝雀落空（如 Wave 0 下发断线 not_connected）且尚无任何机器 succeeded 的批次里的 queued 候选服务器。
func (r *Repo) UnverifiedCanaryCandidates(ctx context.Context) ([]UnverifiedCanaryCandidate, error) {
	var rows []UnverifiedCanaryCandidate
	err := r.d.Conn(ctx).Raw(`
		WITH batch_state AS (
			SELECT batch_id,
			       bool_or(status = 'queued') AS has_queued,
			       bool_or(status IN ('sent', 'staged')) AS has_inflight,
			       bool_or(status = 'succeeded') AS has_succeeded,
			       bool_or(status IN ('rolled_back', 'timed_out')
			               OR (status = 'failed' AND reason_code IS DISTINCT FROM 'not_connected')) AS has_abort
			  FROM server_instance_upgrades
			 WHERE batch_id IN (
			     SELECT DISTINCT batch_id FROM server_instance_upgrades
			      WHERE batch_id IS NOT NULL AND status = 'queued'
			 )
			 GROUP BY batch_id
		)
		SELECT u.batch_id, u.server_id, min(u.wave_index) AS min_wave
		  FROM server_instance_upgrades u
		  JOIN batch_state b ON b.batch_id = u.batch_id
		 WHERE b.has_queued
		   AND NOT b.has_inflight
		   AND NOT b.has_succeeded
		   AND NOT b.has_abort
		   AND u.status = 'queued'
		 GROUP BY u.batch_id, u.server_id
		 ORDER BY u.batch_id, min(u.wave_index), u.server_id`).Scan(&rows).Error
	return rows, err
}

// PromoteReplacementCanary 从后续波次里把指定服务器抽到 wave_index = 0 并提升为 sent 作为替补金丝雀。
func (r *Repo) PromoteReplacementCanary(ctx context.Context, batchID, serverID uuid.UUID, newDeadline time.Time) ([]model.ServerUpgrade, error) {
	var rows []model.ServerUpgrade
	err := r.d.Conn(ctx).Raw(`
		WITH locked AS (
			SELECT u.id
			  FROM server_instance_upgrades u
			 WHERE u.batch_id = ?
			   AND u.server_id = ?
			   AND u.status = 'queued'
			   AND NOT EXISTS (
			       SELECT 1 FROM server_instance_upgrades s2
			        WHERE s2.batch_id = u.batch_id
			          AND (s2.status IN ('sent', 'staged', 'succeeded', 'rolled_back', 'timed_out')
			               OR (s2.status = 'failed' AND s2.reason_code IS DISTINCT FROM 'not_connected'))
			   )
			 ORDER BY u.id
			 FOR UPDATE OF u SKIP LOCKED
		)
		UPDATE server_instance_upgrades u
		   SET wave_index = 0,
		       status = 'sent',
		       deadline_at = ?
		  FROM locked l
		 WHERE u.id = l.id
		   AND u.status = 'queued'
		 RETURNING `+upgradeColumns, batchID, serverID, newDeadline).Scan(&rows).Error
	return rows, err
}

// CancelBatchNoCanary 在替补金丝雀候选耗尽时把该批次剩余 queued 任务全部终结为 cancelled（写明原因与无可用金丝雀详情）。
func (r *Repo) CancelBatchNoCanary(ctx context.Context, batchID uuid.UUID, reason, detail string, now time.Time) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.d.Conn(ctx).Raw(`
		UPDATE server_instance_upgrades
		   SET status = 'cancelled',
		       reason_code = ?,
		       detail = ?,
		       finished_at = ?
		 WHERE batch_id = ?
		   AND status = 'queued'
		 RETURNING server_id`, reason, detail, now, batchID).Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	if ids == nil {
		return []uuid.UUID{}, nil
	}
	return ids, nil
}

// PromoteNextUpgradeWaves 找出前序波次已全部结束、至少有 1 台已验证 succeeded、无熔断失败且已满足观察烘烤窗的批次，
// 把每个符合条件的批次的下一波（最小 wave_index）queued 任务原子提升为 sent 并重置 deadline_at。
// 依赖库内状态推进，面板重启后可无缝续跑；行级 FOR UPDATE SKIP LOCKED 防止多协程重复放行同一行。
func (r *Repo) PromoteNextUpgradeWaves(ctx context.Context, canaryCutoff, waveCutoff, newDeadline time.Time) ([]model.ServerUpgrade, error) {
	var rows []model.ServerUpgrade
	err := r.d.Conn(ctx).Raw(`
		WITH batch_state AS (
			SELECT batch_id,
			       min(wave_index) FILTER (WHERE status = 'queued') AS next_wave,
			       max(wave_index) FILTER (WHERE status NOT IN ('queued', 'cancelled')) AS prev_wave,
			       max(finished_at) FILTER (WHERE status NOT IN ('queued', 'cancelled')) AS prev_finished_at,
			       bool_or(status = 'succeeded') AS has_succeeded,
			       bool_or(status IN ('sent', 'staged')) AS has_inflight,
			       bool_or(status IN ('rolled_back', 'timed_out')
			               OR (status = 'failed' AND reason_code IS DISTINCT FROM 'not_connected')) AS has_abort
			  FROM server_instance_upgrades
			 WHERE batch_id IN (
			     SELECT DISTINCT batch_id FROM server_instance_upgrades
			      WHERE batch_id IS NOT NULL AND status = 'queued'
			 )
			 GROUP BY batch_id
		),
		eligible AS (
			SELECT batch_id, next_wave
			  FROM batch_state
			 WHERE next_wave IS NOT NULL
			   AND has_succeeded
			   AND NOT has_inflight
			   AND NOT has_abort
			   AND prev_finished_at IS NOT NULL
			   AND (
			       (coalesce(prev_wave, 0) = 0 AND prev_finished_at <= ?)
			       OR (coalesce(prev_wave, 0) > 0 AND prev_finished_at <= ?)
			   )
		),
		locked AS (
			SELECT u.id
			  FROM server_instance_upgrades u
			  JOIN eligible e ON e.batch_id = u.batch_id AND e.next_wave = u.wave_index
			 WHERE u.status = 'queued'
			 ORDER BY u.id
			 FOR UPDATE OF u SKIP LOCKED
		)
		UPDATE server_instance_upgrades u
		   SET status = 'sent',
		       deadline_at = ?
		  FROM locked l
		 WHERE u.id = l.id
		   AND u.status = 'queued'
		 RETURNING `+upgradeColumns, canaryCutoff, waveCutoff, newDeadline).Scan(&rows).Error
	return rows, err
}
