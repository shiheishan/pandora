package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/aegispanel/aegis/internal/pkg/reqid"
	"github.com/hibiken/asynq"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type payload struct {
	UserID int64  `json:"user_id"`
	Note   string `json:"note"`
}

func payloadReqID(t *testing.T, task *asynq.Task) string {
	t.Helper()
	var env envelope
	if err := json.Unmarshal(task.Payload(), &env); err != nil {
		t.Fatal(err)
	}
	return env.ReqID
}

func TestNewTaskDecodeRoundTrip(t *testing.T) {
	task, err := NewTask(context.Background(), "demo:run", payload{UserID: 7, Note: "x"})
	if err != nil {
		t.Fatal(err)
	}
	var got payload
	if err := Decode(task, &got); err != nil {
		t.Fatal(err)
	}
	if got.UserID != 7 || got.Note != "x" {
		t.Fatalf("got %+v", got)
	}
	if !reqid.Valid(payloadReqID(t, task)) {
		t.Fatal("missing generated req_id")
	}
}

func TestNewTaskNilData(t *testing.T) {
	task, err := NewTask(context.Background(), "demo:tick", nil)
	if err != nil {
		t.Fatal(err)
	}
	var got payload
	if err := Decode(task, &got); err != nil {
		t.Fatal(err)
	}
}

func TestNewTaskCarriesCtxReqID(t *testing.T) {
	id := reqid.New()
	task, err := NewTask(reqid.With(context.Background(), id), "demo:run", payload{})
	if err != nil {
		t.Fatal(err)
	}
	if payloadReqID(t, task) != id {
		t.Fatal("req_id not propagated")
	}
}

func run(t *testing.T, task *asynq.Task, h asynq.HandlerFunc) error {
	t.Helper()
	return Middleware(zap.NewNop())(h).ProcessTask(context.Background(), task)
}

func TestMiddlewarePutsReqIDInCtx(t *testing.T) {
	id := reqid.New()
	task, _ := NewTask(reqid.With(context.Background(), id), "demo:run", payload{})
	var seen string
	if err := run(t, task, func(ctx context.Context, _ *asynq.Task) error {
		seen = reqid.From(ctx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if seen != id {
		t.Fatalf("seen %q want %q", seen, id)
	}
}

func TestMiddlewareBadPayloadStillRuns(t *testing.T) {
	var seen string
	if err := run(t, asynq.NewTask("demo:raw", []byte("not json")), func(ctx context.Context, _ *asynq.Task) error {
		seen = reqid.From(ctx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !reqid.Valid(seen) {
		t.Fatalf("want generated req_id, got %q", seen)
	}
}

func TestMiddlewareReturnsHandlerError(t *testing.T) {
	want := errors.New("boom")
	task, _ := NewTask(context.Background(), "demo:run", nil)
	if err := run(t, task, func(context.Context, *asynq.Task) error { return want }); !errors.Is(err, want) {
		t.Fatalf("got %v", err)
	}
}

// 任务 ctx 被取消（worker 优雅关停超时后 asynq 先把任务放回队列再取消 ctx，或后台手动取消）不是失败，
// 记 Warn；任务超时（DeadlineExceeded）与 ctx 还活着时的报错仍是 Error。12-24 发布时 notify:dispatch 被截断记成了 error。
func TestMiddlewareLogsInterruptionAsWarn(t *testing.T) {
	cases := []struct {
		name  string
		ctx   func() (context.Context, context.CancelFunc)
		err   func(ctx context.Context) error
		level zapcore.Level
		msg   string
	}{
		{"关停取消", func() (context.Context, context.CancelFunc) { return context.WithCancel(context.Background()) },
			func(ctx context.Context) error { return fmt.Errorf("通知派发: %w", ctx.Err()) }, zapcore.WarnLevel, "task interrupted"},
		{"任务超时", func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), time.Nanosecond)
		},
			func(ctx context.Context) error { <-ctx.Done(); return fmt.Errorf("x: %w", ctx.Err()) }, zapcore.ErrorLevel, "task failed"},
		{"ctx 未取消却报 canceled", func() (context.Context, context.CancelFunc) { return context.WithCancel(context.Background()) },
			func(context.Context) error { return context.Canceled }, zapcore.ErrorLevel, "task failed"},
		{"普通错误", func() (context.Context, context.CancelFunc) { return context.WithCancel(context.Background()) },
			func(context.Context) error { return errors.New("boom") }, zapcore.ErrorLevel, "task failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			core, logs := observer.New(zapcore.DebugLevel)
			ctx, cancel := tc.ctx()
			defer cancel()
			task, _ := NewTask(context.Background(), "demo:run", nil)
			var want error
			err := Middleware(zap.New(core))(asynq.HandlerFunc(func(ctx context.Context, _ *asynq.Task) error {
				if tc.level == zapcore.WarnLevel {
					cancel()
				}
				want = tc.err(ctx)
				return want
			})).ProcessTask(ctx, task)
			if err != want {
				t.Fatalf("返回值被改了: %v", err)
			}
			got := logs.All()
			if len(got) != 1 || got[0].Level != tc.level || got[0].Message != tc.msg {
				t.Fatalf("日志 %+v，要 %s %q", got, tc.level, tc.msg)
			}
		})
	}
}

func TestZapLoggerIsAsynqLogger(t *testing.T) {
	var _ asynq.Logger = ZapLogger{zap.NewNop().Sugar()}
}

func TestPeriodicTaskPayloadStable(t *testing.T) {
	t1 := newPeriodicTask("demo:tick")
	t2 := newPeriodicTask("demo:tick")
	if string(t1.Payload()) != string(t2.Payload()) {
		t.Fatalf("payloads not equal: %q vs %q", t1.Payload(), t2.Payload())
	}
	if reqID := payloadReqID(t, t1); reqID != "" {
		t.Fatalf("expected empty req_id in payload, got %q", reqID)
	}
	var got payload
	if err := Decode(t1, &got); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
}

func TestPeriodicTaskFreshReqIDPerRun(t *testing.T) {
	task := newPeriodicTask("demo:tick")
	var id1, id2 string
	if err := run(t, task, func(ctx context.Context, _ *asynq.Task) error {
		id1 = reqid.From(ctx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := run(t, task, func(ctx context.Context, _ *asynq.Task) error {
		id2 = reqid.From(ctx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !reqid.Valid(id1) {
		t.Fatalf("run 1 got invalid req_id %q", id1)
	}
	if !reqid.Valid(id2) {
		t.Fatalf("run 2 got invalid req_id %q", id2)
	}
	if id1 == id2 {
		t.Fatalf("expected different req_ids, got %q == %q", id1, id2)
	}
}

func TestPurgeInBatchesStopsOnShortBatch(t *testing.T) {
	counts := []int64{10, 10, 3, 10}
	var limits []int
	total, err := PurgeInBatches(context.Background(), 10, 100, func(_ context.Context, limit int) (int64, error) {
		limits = append(limits, limit)
		n := counts[len(limits)-1]
		return n, nil
	})
	if err != nil || total != 23 {
		t.Fatalf("total=%d err=%v，want 23", total, err)
	}
	if len(limits) != 3 {
		t.Fatalf("调用 %d 次，want 3（第三批不满就停）", len(limits))
	}
	for i, l := range limits {
		if l != 10 {
			t.Fatalf("第 %d 次 limit=%d want 10", i+1, l)
		}
	}
}

func TestPurgeInBatchesCapsAtMaxBatches(t *testing.T) {
	calls := 0
	total, err := PurgeInBatches(context.Background(), 5, 4, func(_ context.Context, limit int) (int64, error) {
		calls++
		return int64(limit), nil
	})
	if err != nil || calls != 4 || total != 20 {
		t.Fatalf("calls=%d total=%d err=%v，want 4 次合计 20", calls, total, err)
	}
}

func TestPurgeInBatchesReturnsPartialOnError(t *testing.T) {
	boom := errors.New("删失败")
	calls := 0
	total, err := PurgeInBatches(context.Background(), 5, 10, func(_ context.Context, limit int) (int64, error) {
		calls++
		if calls == 2 {
			return 0, boom
		}
		return int64(limit), nil
	})
	if !errors.Is(err, boom) || total != 5 || calls != 2 {
		t.Fatalf("calls=%d total=%d err=%v，want 第 2 次出错、合计 5", calls, total, err)
	}
}

func TestPurgeInBatchesStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	total, err := PurgeInBatches(ctx, 5, 10, func(_ context.Context, limit int) (int64, error) {
		calls++
		cancel()
		return int64(limit), nil
	})
	if !errors.Is(err, context.Canceled) || calls != 1 || total != 5 {
		t.Fatalf("calls=%d total=%d err=%v，want 取消后不再调", calls, total, err)
	}
}
