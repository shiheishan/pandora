package repo

import (
	"context"

	"github.com/aegispanel/aegis/internal/pkg/integrity"
)

// RetiredRuntimeRows 只读查退役节点残留的运行状态，兼查原因和状态时间；正常退役行全部为空。
func (r *Repo) RetiredRuntimeRows(ctx context.Context) ([]integrity.Row, error) {
	var out []integrity.Row
	err := r.d.Conn(ctx).Raw(`SELECT id::text AS id, count(*) OVER () AS n FROM nodes
 WHERE serving_status = 'retired' AND (runtime_status IS NOT NULL OR runtime_reason IS NOT NULL
 OR runtime_reason_node_id IS NOT NULL OR runtime_state_at IS NOT NULL)
 ORDER BY id DESC LIMIT ?`, integrity.SampleLimit).Scan(&out).Error
	return out, err
}
