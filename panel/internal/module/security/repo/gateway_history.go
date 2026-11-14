package repo

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm/clause"

	"github.com/aegispanel/aegis/internal/module/security/model"
)

// GatewayHistoryFilter 的值只能作为参数参与查询。
type GatewayHistoryFilter struct {
	Kind, IP, Anonymous string
	UserID              *uuid.UUID
	Limit, Offset       int
}

// GatewayHistorySummary 是整张归档表的来源与身份计数。
type GatewayHistorySummary struct {
	Total, Recorded, Loopback, Private, Unknown, Linked, Anonymous, Accounts int64
}

// InsertGatewayHistory 同一源记录只写一次；不同内容的冲突由 service 先核对。
func (r *Repo) InsertGatewayHistory(ctx context.Context, rows []model.GatewayHistory) (int64, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	res := r.d.Conn(ctx).Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&rows, 200)
	return res.RowsAffected, res.Error
}

// GatewayHistoryHashes 一批读取已导入记录，避免逐行查库。
func (r *Repo) GatewayHistoryHashes(ctx context.Context, ids []string) ([]model.GatewayHistory, error) {
	var rows []model.GatewayHistory
	err := r.d.Conn(ctx).Select("source_id, sha256").Where("source_id IN ?", ids).Find(&rows).Error
	return rows, err
}

// LockGatewayImport 串行化本地导入与撤回，锁随事务释放。
func (r *Repo) LockGatewayImport(ctx context.Context) error {
	return r.d.Conn(ctx).Exec("SELECT pg_advisory_xact_lock(hashtext('guard.gateway_history'))").Error
}

// ListGatewayHistory 不混入实时防御读模型。
func (r *Repo) ListGatewayHistory(ctx context.Context, f GatewayHistoryFilter) ([]model.GatewayHistory, int64, error) {
	q := r.d.Conn(ctx).Model(&model.GatewayHistory{})
	if f.Kind != "" {
		q = q.Where("kind = ?", f.Kind)
	}
	if f.IP != "" {
		q = q.Where("ip = ?", f.IP)
	}
	if f.UserID != nil {
		q = q.Where("user_id = ?", *f.UserID)
	}
	switch f.Anonymous {
	case "":
	case "all":
		q = q.Where("user_id IS NULL")
	case "identity_unknown":
		q = q.Where("user_id IS NULL AND source_quality = 'recorded'")
	default:
		q = q.Where("user_id IS NULL AND source_quality = ?", f.Anonymous)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.GatewayHistory
	err := q.Order("at DESC, source_id").Limit(f.Limit).Offset(f.Offset).Find(&rows).Error
	return rows, total, err
}

// GatewayHistorySummary 只读计数，不解封证据。
func (r *Repo) GatewayHistorySummary(ctx context.Context) (GatewayHistorySummary, error) {
	var out GatewayHistorySummary
	err := r.d.Conn(ctx).Raw(`
		SELECT count(*) AS total,
		       count(*) FILTER (WHERE source_quality = 'recorded') AS recorded,
		       count(*) FILTER (WHERE source_quality = 'loopback') AS loopback,
		       count(*) FILTER (WHERE source_quality = 'private') AS private,
		       count(*) FILTER (WHERE source_quality = 'unknown') AS unknown,
		       count(*) FILTER (WHERE user_id IS NOT NULL) AS linked,
		       count(*) FILTER (WHERE user_id IS NULL) AS anonymous,
		       count(DISTINCT user_id) AS accounts
		  FROM guard_gateway_history`).Scan(&out).Error
	return out, err
}

// DeleteGatewayBatch 只撤销指定导入批次，由专用函数越过只追加保护。
func (r *Repo) DeleteGatewayBatch(ctx context.Context, batch uuid.UUID) (int64, error) {
	var n int64
	err := r.d.Conn(ctx).Raw("SELECT rollback_guard_gateway_history(?)", batch).Scan(&n).Error
	return n, err
}
