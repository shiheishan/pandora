// Package task 是 access 模块的 asynq 任务：节点访问留证的保留期清理。
package task

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"go.uber.org/zap"

	"github.com/aegispanel/aegis/internal/module/access/service"
	"github.com/aegispanel/aegis/internal/pkg/jobs"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
)

// TypeRetention 是访问留证保留期清理任务类型。
const TypeRetention = "retention:access"

const (
	purgeBatch = 5000
	maxBatches = 200
)

// Service 是任务用到的 access service 方法。
type Service interface {
	PurgeRetention(ctx context.Context, table string, now time.Time, batch int) (int64, error)
}

// Module 注册 access 相关的 asynq 任务与定时调度。
type Module struct {
	svc Service
	now func() time.Time
}

// New 构造 access 任务模块；时钟默认为 time.Now。
func New(svc Service) *Module {
	return &Module{svc: svc, now: time.Now}
}

// Register 把任务处理函数挂到 mux。
func (m *Module) Register(mux *asynq.ServeMux) {
	mux.HandleFunc(TypeRetention, m.retention)
}

// Periodic 声明访问留证保留期清理（每天凌晨）。
func (m *Module) Periodic() []jobs.Periodic {
	return []jobs.Periodic{{
		Cronspec: "52 3 * * *",
		Type:     TypeRetention,
		Opts: []asynq.Option{
			asynq.Queue("low"),
			asynq.MaxRetry(0),
			asynq.Timeout(10 * time.Minute),
			asynq.Unique(23 * time.Hour),
		},
	}}
}

func (m *Module) retention(ctx context.Context, _ *asynq.Task) error {
	now := m.now()
	fields := make([]zap.Field, 0, len(service.RetentionTables)+1)
	var total int64
	for _, table := range service.RetentionTables {
		deleted, err := jobs.PurgeInBatches(ctx, purgeBatch, maxBatches, func(ctx context.Context, limit int) (int64, error) {
			return m.svc.PurgeRetention(ctx, table, now, limit)
		})
		if err != nil {
			if ctx.Err() != nil {
				return err
			}
			return fmt.Errorf("访问留证保留期清理 %s: %w", table, err)
		}
		total += deleted
		fields = append(fields, zap.Int64(table, deleted))
	}
	plog.From(ctx).Info("access retention done", append([]zap.Field{zap.Int64("total", total)}, fields...)...)
	return nil
}
