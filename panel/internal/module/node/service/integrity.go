package service

import (
	"context"

	"github.com/aegispanel/aegis/internal/pkg/integrity"
)

// CheckRetiredRuntime 检查退役后的运行状态残留，只报警不修数据。
// 00144 CHECK 保护 runtime_status；这里同时检查原因与时间，覆盖历史残留和不完整的清理。
func (s *Service) CheckRetiredRuntime(ctx context.Context) (integrity.Result, error) {
	rows, err := s.repo.RetiredRuntimeRows(ctx)
	if err != nil {
		return integrity.Result{}, err
	}
	return integrity.FromRows(rows), nil
}
