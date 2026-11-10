// 节点通道会话写的列：服务器的自报信息与心跳时间、节点的运行状态与配置回执。各一条语句、按主键；
// 只在值真的变了时写（IS DISTINCT FROM），心跳时间除外（每拍写）。
package repo

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// ServerAgentInfo 是 Hello 带的自报信息；nil 存 NULL（未知）。调用方已按列约束截断与校验。
type ServerAgentInfo struct {
	AgentVersion, BinarySHA256, Hostname, OSName, Architecture *string
	CPUCores, MemoryMB, DiskGB                                 *int32
}

// UpdateServerAgent 写服务器的自报信息；与库里相同时不写。返回是否写了。已删除的服务器不写。
func (r *Repo) UpdateServerAgent(ctx context.Context, serverID uuid.UUID, in ServerAgentInfo) (bool, error) {
	res := r.d.Conn(ctx).Exec(`UPDATE servers SET
  agent_version = ?, binary_sha256 = ?, hostname = ?, os_name = ?, architecture = ?,
  cpu_cores = ?, memory_mb = ?, disk_gb = ?
WHERE id = ? AND deleted_at IS NULL
  AND ROW(agent_version, binary_sha256, hostname, os_name, architecture, cpu_cores, memory_mb, disk_gb)
      IS DISTINCT FROM ROW(CAST(? AS text), CAST(? AS text), CAST(? AS text), CAST(? AS text), CAST(? AS text),
                           CAST(? AS integer), CAST(? AS integer), CAST(? AS integer))`,
		in.AgentVersion, in.BinarySHA256, in.Hostname, in.OSName, in.Architecture, in.CPUCores, in.MemoryMB, in.DiskGB,
		serverID,
		in.AgentVersion, in.BinarySHA256, in.Hostname, in.OSName, in.Architecture, in.CPUCores, in.MemoryMB, in.DiskGB)
	return res.RowsAffected > 0, res.Error
}

// TouchServerHeartbeat 写服务器的最后心跳时间（每拍写）。已删除的服务器不写。
// 返回写之前的心跳时间，给「离线 → 在线」翻转判断用；没有行时 found 为 false。
func (r *Repo) TouchServerHeartbeat(ctx context.Context, serverID uuid.UUID, at time.Time) (prev *time.Time, found bool, err error) {
	var rows []struct {
		Prev *time.Time `gorm:"column:prev"`
	}
	err = r.d.Conn(ctx).Raw(`UPDATE servers SET last_heartbeat_at = ? WHERE id = ? AND deleted_at IS NULL
RETURNING old.last_heartbeat_at AS prev`, at, serverID).Scan(&rows).Error
	if err != nil {
		return nil, false, err
	}
	if len(rows) == 0 {
		return nil, false, nil
	}
	return rows[0].Prev, true, nil
}

// NodeRuntimeRow 是一个节点的运行状态（Status 取 running / degraded / down；Reason 为 nil 存 NULL）。
type NodeRuntimeRow struct {
	NodeID          uuid.UUID  `json:"id"`
	Status          string     `json:"status"`
	Reason          *string    `json:"reason"`
	ReasonNodeID    *uuid.UUID `json:"reason_node_id"`
	CertIdentifier  *string    `json:"cert_identifier"`
	CertNotAfter    *time.Time `json:"cert_not_after"`
	CertErrorCode   *string    `json:"cert_error_code"`
	CertErrorDetail *string    `json:"cert_error_detail"`
	CertNextAttempt *time.Time `json:"cert_next_attempt_at"`
	// REALITY 目标站自测结果（迁移 00124）：没带时七列全 nil
	RealityCheckedAt   *time.Time `json:"reality_checked_at"`
	RealityErrorCode   *string    `json:"reality_error_code"`
	RealityTLS13       *bool      `json:"reality_tls13"`
	RealityHybridOK    *bool      `json:"reality_hybrid_ok"`
	RealityGroup       *int32     `json:"reality_group"`
	RealityH2          *bool      `json:"reality_h2"`
	RealityHandshakeMS *int32     `json:"reality_handshake_ms"`
}

// UpdateNodeRuntimes 一条语句写一拍里多个节点的运行状态、证书状态与 REALITY 自测结果：只写这台服务器名下、未删除、
// 且运行状态三元组、证书五元组或自测七元组真的变了的节点（自测结果带检测时间，节点每测一次才变一次）；
// runtime_state_at 只在运行状态变化时前进，cert_state_at 只在证书五元组变化时前进（全空则 NULL，否则为 at）。
// runtime_reason_node_id 只保留同一台服务器上未删除的占用节点 id，否则置 NULL。
// 返回写了的节点 id。rows 里节点 id 不重复（调用方去重）。
//
// 用 jsonb_to_recordset 传一批行：GORM 会把切片参数展开成逗号列表，unnest(?::uuid[]) 这类写法传不了数组。
func (r *Repo) UpdateNodeRuntimes(ctx context.Context, serverID uuid.UUID, rows []NodeRuntimeRow, at time.Time) ([]uuid.UUID, error) {
	if len(rows) == 0 {
		return []uuid.UUID{}, nil
	}
	payload, err := json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	err = r.d.Conn(ctx).Raw(`WITH v AS (
  SELECT x.id, x.status, x.reason, o.id AS reason_node_id,
         x.cert_identifier, x.cert_not_after, x.cert_error_code, x.cert_error_detail, x.cert_next_attempt_at,
         x.reality_checked_at, x.reality_error_code, x.reality_tls13, x.reality_hybrid_ok, x.reality_group, x.reality_h2,
         x.reality_handshake_ms
  FROM jsonb_to_recordset(CAST(? AS jsonb)) AS x(
    id uuid, status text, reason text, reason_node_id uuid,
    cert_identifier text, cert_not_after timestamptz, cert_error_code text, cert_error_detail text, cert_next_attempt_at timestamptz,
    reality_checked_at timestamptz, reality_error_code text, reality_tls13 boolean, reality_hybrid_ok boolean,
    reality_group integer, reality_h2 boolean, reality_handshake_ms integer
  )
  LEFT JOIN nodes o ON o.id = x.reason_node_id AND o.server_id = ? AND o.deleted_at IS NULL
)
UPDATE nodes n SET
  runtime_status = v.status,
  runtime_reason = v.reason,
  runtime_reason_node_id = v.reason_node_id,
  runtime_state_at = CASE
    WHEN ROW(n.runtime_status, n.runtime_reason, n.runtime_reason_node_id)
         IS DISTINCT FROM ROW(v.status, v.reason, v.reason_node_id)
    THEN CAST(? AS timestamptz) ELSE n.runtime_state_at END,
  cert_identifier = v.cert_identifier,
  cert_not_after = v.cert_not_after,
  cert_error_code = v.cert_error_code,
  cert_error_detail = v.cert_error_detail,
  cert_next_attempt_at = v.cert_next_attempt_at,
  cert_state_at = CASE
    WHEN ROW(n.cert_identifier, n.cert_not_after, n.cert_error_code, n.cert_error_detail, n.cert_next_attempt_at)
         IS DISTINCT FROM ROW(v.cert_identifier, v.cert_not_after, v.cert_error_code, v.cert_error_detail, v.cert_next_attempt_at)
    THEN CASE
      WHEN v.cert_identifier IS NULL AND v.cert_not_after IS NULL AND v.cert_error_code IS NULL
           AND v.cert_error_detail IS NULL AND v.cert_next_attempt_at IS NULL
      THEN NULL
      ELSE CAST(? AS timestamptz)
    END
    ELSE n.cert_state_at
  END,
  reality_checked_at = v.reality_checked_at,
  reality_error_code = v.reality_error_code,
  reality_tls13 = v.reality_tls13,
  reality_hybrid_ok = v.reality_hybrid_ok,
  reality_group = v.reality_group,
  reality_h2 = v.reality_h2,
  reality_handshake_ms = v.reality_handshake_ms
FROM v
WHERE n.id = v.id AND n.server_id = ? AND n.deleted_at IS NULL
  AND (
    ROW(n.runtime_status, n.runtime_reason, n.runtime_reason_node_id)
        IS DISTINCT FROM ROW(v.status, v.reason, v.reason_node_id)
    OR ROW(n.cert_identifier, n.cert_not_after, n.cert_error_code, n.cert_error_detail, n.cert_next_attempt_at)
        IS DISTINCT FROM ROW(v.cert_identifier, v.cert_not_after, v.cert_error_code, v.cert_error_detail, v.cert_next_attempt_at)
    OR ROW(n.reality_checked_at, n.reality_error_code, n.reality_tls13, n.reality_hybrid_ok, n.reality_group, n.reality_h2,
           n.reality_handshake_ms)
        IS DISTINCT FROM ROW(v.reality_checked_at, v.reality_error_code, v.reality_tls13, v.reality_hybrid_ok, v.reality_group,
           v.reality_h2, v.reality_handshake_ms)
  )
RETURNING n.id`, string(payload), serverID, at, at, serverID).Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []uuid.UUID{}, nil
	}
	return ids, nil
}

// MarkConfigApplied 记节点已应用某版配置：写 applied_config_*，清掉 apply_failed_*（成功应用了更新的版本）。
// 已是这一版且没有失败记录时不写。只写这台服务器名下、未删除的节点。返回是否写了。
func (r *Repo) MarkConfigApplied(ctx context.Context, serverID, nodeID uuid.UUID, sha string, at time.Time) (bool, error) {
	res := r.d.Conn(ctx).Exec(`UPDATE nodes SET
  applied_config_sha256 = ?, applied_config_at = ?,
  apply_failed_sha256 = NULL, apply_failed_reason = NULL, apply_failed_detail = NULL, apply_failed_at = NULL
WHERE id = ? AND server_id = ? AND deleted_at IS NULL
  AND (applied_config_sha256 IS DISTINCT FROM ? OR apply_failed_sha256 IS NOT NULL)`,
		sha, at, nodeID, serverID, sha)
	return res.RowsAffected > 0, res.Error
}

// MarkConfigFailed 记节点某版配置装不上：写 apply_failed_*（已应用的版本不动，旧配置仍在服务）。
// 与库里的失败记录（摘要、原因、详情）相同时不写。只写这台服务器名下、未删除的节点。返回是否写了。
func (r *Repo) MarkConfigFailed(ctx context.Context, serverID, nodeID uuid.UUID, sha, reason string, detail *string, at time.Time) (bool, error) {
	res := r.d.Conn(ctx).Exec(`UPDATE nodes SET
  apply_failed_sha256 = ?, apply_failed_reason = ?, apply_failed_detail = ?, apply_failed_at = ?
WHERE id = ? AND server_id = ? AND deleted_at IS NULL
  AND ROW(apply_failed_sha256, apply_failed_reason, apply_failed_detail)
      IS DISTINCT FROM ROW(CAST(? AS text), CAST(? AS text), CAST(? AS text))`,
		sha, reason, detail, at, nodeID, serverID, sha, reason, detail)
	return res.RowsAffected > 0, res.Error
}
