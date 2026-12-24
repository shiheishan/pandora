// Package task 是 behavior 模块的 asynq 任务：每天按后台「数据保留」清理过期的站内行为事件。
package task

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"go.uber.org/zap"

	"github.com/aegispanel/aegis/internal/module/behavior/service"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/jobs"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
)

// TypeRetention 是行为事件保留期清理任务类型。
const TypeRetention = "retention:behavior"

const (
	purgeBatch = 5000 // 每批删除行数
	maxBatches = 200  // 单次任务最多批数，删不完留给明天
)

// Purger 是任务用到的 service 方法；*service.Service 实现它。
type Purger interface {
	Purge(ctx context.Context, before time.Time, batch int) (int64, error)
}

var _ Purger = (*service.Service)(nil)

// Module 注册 behavior 的 asynq 任务与定时调度。
type Module struct {
	svc      Purger
	settings settingssvc.RetentionSource // 后台「数据保留」设置；nil（单测）按缺省值
	now      func() time.Time
}

// New 构造任务模块；时钟默认为 time.Now。保留期每次运行现读（缺省 90 天）。
func New(svc Purger, retention settingssvc.RetentionSource) *Module {
	return &Module{svc: svc, settings: retention, now: time.Now}
}

// Register 把任务处理函数挂到 mux。
func (m *Module) Register(mux *asynq.ServeMux) {
	mux.HandleFunc(TypeRetention, m.retention)
}

// Periodic 声明每天一次的保留期清理（分钟表见 .agents/rules/panel-app.md）。
func (m *Module) Periodic() []jobs.Periodic {
	return []jobs.Periodic{
		{
			Cronspec: "43 3 * * *",
			Type:     TypeRetention,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(5 * time.Minute),
				asynq.Unique(23 * time.Hour),
			},
		},
	}
}

func (m *Module) retention(ctx context.Context, _ *asynq.Task) error {
	r, err := settingssvc.ReadRetention(ctx, m.settings)
	if err != nil {
		return fmt.Errorf("行为事件保留期清理：读数据保留设置: %w", err)
	}
	before := m.now().AddDate(0, 0, -r.Get(settingssvc.RetentionBehavior))
	total, err := jobs.PurgeInBatches(ctx, purgeBatch, maxBatches, func(ctx context.Context, limit int) (int64, error) {
		return m.svc.Purge(ctx, before, limit)
	})
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		return fmt.Errorf("行为事件保留期清理: %w", err)
	}
	plog.From(ctx).Info("behavior retention done", zap.Int64("deleted", total))
	return nil
}

var _ jobs.Module = (*Module)(nil)
