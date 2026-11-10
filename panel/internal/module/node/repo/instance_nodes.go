// 每台机器各自报的节点运行状态与配置回执（server_instance_nodes，迁移 00131）。
// nodes 上合并的那份由 session.go 照旧写；这里只多记「是哪台机器报的」，只在值变了时写。
package repo

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// UpsertInstanceRuntimes 写这台机器一拍心跳里的节点运行状态：只写这台服务器名下、未删除的节点，
// 且状态与原因真的变了才写；runtime_state_at 只在变化时前进。rows 与 UpdateNodeRuntimes 是同一份（调用方已去重）。
func (r *Repo) UpsertInstanceRuntimes(ctx context.Context, serverID, instanceID uuid.UUID, rows []NodeRuntimeRow, at time.Time) error {
	if len(rows) == 0 {
		return nil
	}
	payload, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return r.d.Conn(ctx).Exec(`INSERT INTO server_instance_nodes AS s (instance_id, node_id, runtime_status, runtime_reason, runtime_state_at)
SELECT ?, x.id, x.status, x.reason, CAST(? AS timestamptz)
  FROM jsonb_to_recordset(CAST(? AS jsonb)) AS x(id uuid, status text, reason text)
  JOIN nodes n ON n.id = x.id AND n.server_id = ? AND n.deleted_at IS NULL
ON CONFLICT (instance_id, node_id) DO UPDATE SET
  runtime_status = EXCLUDED.runtime_status, runtime_reason = EXCLUDED.runtime_reason,
  runtime_state_at = EXCLUDED.runtime_state_at
WHERE ROW(s.runtime_status, s.runtime_reason) IS DISTINCT FROM ROW(EXCLUDED.runtime_status, EXCLUDED.runtime_reason)`,
		instanceID, at, string(payload), serverID).Error
}

// MarkInstanceConfigApplied 记这台机器上节点已应用某版配置（清掉这台机器的失败记录）；已是这一版且没有失败记录时不写。
func (r *Repo) MarkInstanceConfigApplied(ctx context.Context, serverID, instanceID, nodeID uuid.UUID, sha string, at time.Time) error {
	return r.d.Conn(ctx).Exec(`INSERT INTO server_instance_nodes AS s (instance_id, node_id, applied_config_sha256, applied_config_at)
SELECT ?, n.id, ?, ? FROM nodes n WHERE n.id = ? AND n.server_id = ? AND n.deleted_at IS NULL
ON CONFLICT (instance_id, node_id) DO UPDATE SET
  applied_config_sha256 = EXCLUDED.applied_config_sha256, applied_config_at = EXCLUDED.applied_config_at,
  apply_failed_sha256 = NULL, apply_failed_reason = NULL, apply_failed_at = NULL
WHERE s.applied_config_sha256 IS DISTINCT FROM EXCLUDED.applied_config_sha256 OR s.apply_failed_sha256 IS NOT NULL`,
		instanceID, sha, at, nodeID, serverID).Error
}

// MarkInstanceConfigFailed 记这台机器上节点某版配置装不上（已应用的版本不动）；与已有失败记录相同时不写。
func (r *Repo) MarkInstanceConfigFailed(ctx context.Context, serverID, instanceID, nodeID uuid.UUID, sha, reason string, at time.Time) error {
	return r.d.Conn(ctx).Exec(`INSERT INTO server_instance_nodes AS s (instance_id, node_id, apply_failed_sha256, apply_failed_reason, apply_failed_at)
SELECT ?, n.id, ?, ?, ? FROM nodes n WHERE n.id = ? AND n.server_id = ? AND n.deleted_at IS NULL
ON CONFLICT (instance_id, node_id) DO UPDATE SET
  apply_failed_sha256 = EXCLUDED.apply_failed_sha256, apply_failed_reason = EXCLUDED.apply_failed_reason,
  apply_failed_at = EXCLUDED.apply_failed_at
WHERE ROW(s.apply_failed_sha256, s.apply_failed_reason) IS DISTINCT FROM ROW(EXCLUDED.apply_failed_sha256, EXCLUDED.apply_failed_reason)`,
		instanceID, sha, reason, at, nodeID, serverID).Error
}

// InstanceNodeState 是一台机器上一个节点的状态。
type InstanceNodeState struct {
	InstanceID    uuid.UUID `gorm:"column:instance_id"`
	NodeID        uuid.UUID `gorm:"column:node_id"`
	RuntimeStatus *string   `gorm:"column:runtime_status"`
	AppliedSHA256 *string   `gorm:"column:applied_config_sha256"`
	FailedSHA256  *string   `gorm:"column:apply_failed_sha256"`
}

// InstanceNodeStates 取这台服务器各台机器报过的节点状态，只含此刻仍在这台服务器名下、未删除的节点。
func (r *Repo) InstanceNodeStates(ctx context.Context, serverID uuid.UUID) ([]InstanceNodeState, error) {
	var rows []InstanceNodeState
	err := r.d.Conn(ctx).Raw(`SELECT s.instance_id, s.node_id, s.runtime_status, s.applied_config_sha256, s.apply_failed_sha256
  FROM server_instance_nodes s
  JOIN server_instances si ON si.id = s.instance_id AND si.server_id = ?
  JOIN nodes n ON n.id = s.node_id AND n.server_id = ? AND n.deleted_at IS NULL`, serverID, serverID).Scan(&rows).Error
	return rows, err
}
