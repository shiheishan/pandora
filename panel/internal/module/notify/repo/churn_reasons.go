package repo

import (
	"context"
	"time"

	"github.com/aegispanel/aegis/internal/module/notify/model"
	"github.com/google/uuid"
	"gorm.io/gorm/clause"
)

// InsertChurnReason 记一条没续原因；这份订阅这一期已有记录时不改、返回 false。
func (r *Repo) InsertChurnReason(ctx context.Context, c *model.ChurnReason) (bool, error) {
	res := r.d.Conn(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(c)
	return res.RowsAffected == 1, res.Error
}

// ChurnReasonOf 读这份订阅这一期记下的原因；没有 ok 为 false。
func (r *Repo) ChurnReasonOf(ctx context.Context, subID uuid.UUID, periodEnd time.Time) (string, bool, error) {
	var rows []model.ChurnReason
	err := r.d.Conn(ctx).Where("subscription_id = ? AND period_end = ?", subID, periodEnd).Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return "", false, err
	}
	return rows[0].Reason, true, nil
}

// ChurnReasonCount 是一种原因的次数：Total 是全部，Recent 是 since 之后记的。
type ChurnReasonCount struct {
	Reason string `gorm:"column:reason"`
	Total  int64  `gorm:"column:total"`
	Recent int64  `gorm:"column:recent"`
}

// ChurnReasonCounts 按原因数次数（一条 SQL）；没有记录的原因不在结果里。
func (r *Repo) ChurnReasonCounts(ctx context.Context, since time.Time) ([]ChurnReasonCount, error) {
	out := []ChurnReasonCount{}
	err := r.d.Conn(ctx).Raw(`
		SELECT reason, count(*) AS total, count(*) FILTER (WHERE created_at >= ?) AS recent
		  FROM notify_churn_reasons
		 GROUP BY reason
		 ORDER BY reason`, since).Scan(&out).Error
	return out, err
}
