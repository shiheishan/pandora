package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/hibiken/asynq"

	reportsvc "github.com/aegispanel/aegis/internal/module/report/service"
)

// workerQueues 是 worker 处理的队列（与 worker.go 的 asynq.Config.Queues 同名）。
var workerQueues = []string{"critical", "default", "low"}

// reportQueues 让 report 的系统状态页读 asynq 队列：只读 Redis 里 asynq 自己的统计，不碰任务。
type reportQueues struct{ in *asynq.Inspector }

var _ reportsvc.TaskQueues = reportQueues{}

// TaskQueueStats 读三个队列的快照与在跑的 worker 数。还没进过任务的队列 asynq 不登记，按全 0 算。
// Inspector 不收 ctx：调用方的 5 秒探测期限管不到它，靠 Redis 客户端自己的读写超时兜底。
func (a reportQueues) TaskQueueStats(ctx context.Context) (reportsvc.TaskQueueStats, error) {
	if err := ctx.Err(); err != nil {
		return reportsvc.TaskQueueStats{}, err
	}
	servers, err := a.in.Servers()
	if err != nil {
		return reportsvc.TaskQueueStats{}, fmt.Errorf("读 worker 心跳: %w", err)
	}
	known, err := a.in.Queues()
	if err != nil {
		return reportsvc.TaskQueueStats{}, fmt.Errorf("读队列列表: %w", err)
	}
	out := reportsvc.TaskQueueStats{Workers: len(servers), Queues: make([]reportsvc.TaskQueue, 0, len(workerQueues))}
	for _, name := range workerQueues {
		q := reportsvc.TaskQueue{Name: name}
		if slices.Contains(known, name) {
			info, err := a.in.GetQueueInfo(name)
			if err != nil {
				return reportsvc.TaskQueueStats{}, fmt.Errorf("读队列 %s: %w", name, err)
			}
			q.Pending, q.Active, q.Retry, q.Archived = info.Pending, info.Active, info.Retry, info.Archived
			q.FailedToday, q.Latency, q.Paused = info.Failed, info.Latency, info.Paused
		}
		out.Queues = append(out.Queues, q)
	}
	return out, nil
}
