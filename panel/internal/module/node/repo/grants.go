package repo

// 独立节点授权（node_grants 表）的数据访问层：某个节点单独授权给某个用户。

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/node/model"
	"github.com/aegispanel/aegis/internal/pkg/db"
)

var (
	// ErrGrantExists 表示这个用户已经有这个节点的有效授权（node_grants_active_uidx）。
	ErrGrantExists = errors.New("node: 该用户已有这个节点的有效授权")
	// ErrGrantCheck 表示授权数据不满足库 CHECK 约束。
	ErrGrantCheck = errors.New("node: 授权数据不满足库约束")
)

var grantErrs = db.ConstraintErrors{
	ByCode: map[string]error{db.CodeUnique: ErrGrantExists, db.CodeCheck: ErrGrantCheck},
}

// GrantRow 是一条授权加上节点与用户的展示信息（列表用）。
type GrantRow struct {
	model.NodeGrant
	NodeName string
}

// InsertGrant 新增一条有效授权，返回写后的行。同一（节点, 用户）已有有效授权返回 ErrGrantExists。
func (r *Repo) InsertGrant(ctx context.Context, g *model.NodeGrant) error {
	if err := r.d.Conn(ctx).Create(g).Error; err != nil {
		return grantErrs.Map(err)
	}
	return nil
}

// LockGrant 按 id 取一条授权并加行锁（改与收回用）；没有返回 false。
func (r *Repo) LockGrant(ctx context.Context, id uuid.UUID) (model.NodeGrant, bool, error) {
	var out []model.NodeGrant
	err := r.d.Conn(ctx).Raw("SELECT * FROM node_grants WHERE id = ? FOR UPDATE", id).Scan(&out).Error
	if err != nil || len(out) == 0 {
		return model.NodeGrant{}, false, err
	}
	return out[0], true, nil
}

// UpdateGrantFields 改授权的到期时间与备注（只改传进来的列）。
func (r *Repo) UpdateGrantFields(ctx context.Context, id uuid.UUID, fields map[string]any) error {
	fields["updated_at"] = time.Now()
	return grantErrs.Map(r.d.Conn(ctx).Model(&model.NodeGrant{}).Where("id = ?", id).Updates(fields).Error)
}

// RevokeGrant 把一条有效授权收回；返回是否真收回了一行（已收回或已到期的不动）。
func (r *Repo) RevokeGrant(ctx context.Context, id uuid.UUID, now time.Time) (bool, error) {
	res := r.d.Conn(ctx).Exec(
		"UPDATE node_grants SET status = 'revoked', revoked_at = ?, updated_at = ? WHERE id = ? AND status = 'active'", now, now, id)
	return res.RowsAffected == 1, res.Error
}

// ListGrantsByUser 列出一个用户的全部授权（含收回、到期的），新的在前。永不为 nil。
func (r *Repo) ListGrantsByUser(ctx context.Context, userID uuid.UUID) ([]GrantRow, error) {
	return r.listGrants(ctx, "g.user_id = ?", userID)
}

// ListGrantsByNode 列出一个节点的全部授权，新的在前。永不为 nil。
func (r *Repo) ListGrantsByNode(ctx context.Context, nodeID uuid.UUID) ([]GrantRow, error) {
	return r.listGrants(ctx, "g.node_id = ?", nodeID)
}

func (r *Repo) listGrants(ctx context.Context, cond string, arg any) ([]GrantRow, error) {
	var out []GrantRow
	err := r.d.Conn(ctx).Raw(`
		SELECT g.*, coalesce(nullif(n.display_name, ''), n.name) AS node_name
		  FROM node_grants g JOIN nodes n ON n.id = g.node_id
		 WHERE `+cond+`
		 ORDER BY g.created_at DESC, g.id DESC LIMIT 500`, arg).Scan(&out).Error
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []GrantRow{}
	}
	return out, nil
}

// ActiveGrantNodeIDs 是绑在这一份订阅上、当前有效（未收回、未到期）授权的节点 id。永不为 nil。
func (r *Repo) ActiveGrantNodeIDs(ctx context.Context, subscriptionID uuid.UUID, now time.Time) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := r.d.Conn(ctx).Raw(`
		SELECT node_id FROM node_grants
		 WHERE subscription_id = ? AND status = 'active' AND (expires_at IS NULL OR expires_at > ?)
		 ORDER BY node_id`, subscriptionID, now).Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return ids, nil
}

// ActiveGrantsByNodes 是这些节点当前有效、已绑订阅的授权：节点 id → 订阅 id（按订阅 id 升序）。名单用。
func (r *Repo) ActiveGrantsByNodes(ctx context.Context, nodeIDs []uuid.UUID, now time.Time) (map[uuid.UUID][]uuid.UUID, error) {
	out := map[uuid.UUID][]uuid.UUID{}
	if len(nodeIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		NodeID         uuid.UUID
		SubscriptionID uuid.UUID
	}
	err := r.d.Conn(ctx).Raw(`
		SELECT node_id, subscription_id FROM node_grants
		 WHERE node_id IN ? AND status = 'active' AND subscription_id IS NOT NULL AND (expires_at IS NULL OR expires_at > ?)
		 ORDER BY node_id, subscription_id`, nodeIDs, now).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.NodeID] = append(out[row.NodeID], row.SubscriptionID)
	}
	return out, nil
}

// SetGrantSubscription 把一条有效授权改绑到另一份订阅（调用方已锁授权行、校验过订阅）。
func (r *Repo) SetGrantSubscription(ctx context.Context, id, subscriptionID uuid.UUID, now time.Time) error {
	return grantErrs.Map(r.d.Conn(ctx).Exec(
		"UPDATE node_grants SET subscription_id = ?, updated_at = ? WHERE id = ? AND status = 'active'", subscriptionID, now, id).Error)
}

// ExpireDueGrants 把到期的有效授权翻成 expired，返回翻了多少条（周期任务用，翻了就要推进名单纪元）。
func (r *Repo) ExpireDueGrants(ctx context.Context, now time.Time) (int64, error) {
	res := r.d.Conn(ctx).Exec(
		"UPDATE node_grants SET status = 'expired', updated_at = ? WHERE status = 'active' AND expires_at IS NOT NULL AND expires_at <= ?", now, now)
	return res.RowsAffected, res.Error
}
