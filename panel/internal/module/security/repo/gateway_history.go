package repo

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm/clause"

	"github.com/aegispanel/aegis/internal/module/security/model"
)

// GatewayHistoryFilter 的值只能作为参数参与查询。
type GatewayHistoryFilter struct {
	Kind, IP      string
	UserID        *uuid.UUID
	Limit, Offset int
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
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.GatewayHistory
	err := q.Order("at DESC, source_id").Limit(f.Limit).Offset(f.Offset).Find(&rows).Error
	return rows, total, err
}

// DeleteGatewayBatch 只撤销指定导入批次，由专用函数越过只追加保护。
func (r *Repo) DeleteGatewayBatch(ctx context.Context, batch uuid.UUID) (int64, error) {
	var n int64
	err := r.d.Conn(ctx).Raw("SELECT rollback_guard_gateway_history(?)", batch).Scan(&n).Error
	return n, err
}
