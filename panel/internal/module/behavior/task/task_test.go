package task

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
)

type purgeCall struct {
	before time.Time
	batch  int
}

// fakePurger 按 counts 依次回每批删了几行；负数表示那一批出错。
type fakePurger struct {
	counts []int64
	calls  []purgeCall
}

func (f *fakePurger) Purge(_ context.Context, before time.Time, batch int) (int64, error) {
	i := len(f.calls)
	f.calls = append(f.calls, purgeCall{before: before, batch: batch})
	if i >= len(f.counts) {
		return 0, nil
	}
	if f.counts[i] < 0 {
		return 0, errors.New("purge failed")
	}
	return f.counts[i], nil
}

type fixedRetention struct{ r settingssvc.Retention }

func (f fixedRetention) Retention(context.Context) (settingssvc.Retention, error) { return f.r, nil }

var fixed = time.Date(2027, 1, 15, 3, 43, 0, 0, time.UTC)

func run(m *Module) error {
	m.now = func() time.Time { return fixed }
	return m.retention(context.Background(), asynq.NewTask(TypeRetention, nil))
}

// 缺省留 90 天；一批删满就接着删，没删满就停。
func TestRetentionPurgesInBatchesWithDefault(t *testing.T) {
	fp := &fakePurger{counts: []int64{purgeBatch, purgeBatch, 10}}
	if err := run(New(fp, nil)); err != nil {
		t.Fatal(err)
	}
	if len(fp.calls) != 3 {
		t.Fatalf("应删 3 批，实际 %d", len(fp.calls))
	}
	want := fixed.AddDate(0, 0, -90)
	for i, c := range fp.calls {
		if !c.before.Equal(want) || c.batch != purgeBatch {
			t.Errorf("第 %d 批 before=%v batch=%d，want %v / %d", i, c.before, c.batch, want, purgeBatch)
		}
	}
}

// 保留期每次运行现读后台「数据保留」。
func TestRetentionReadsSettings(t *testing.T) {
	r := settingssvc.DefaultRetention()
	r.Days[settingssvc.RetentionBehavior] = 30
	fp := &fakePurger{counts: []int64{3}}
	if err := run(New(fp, fixedRetention{r})); err != nil {
		t.Fatal(err)
	}
	if len(fp.calls) != 1 || !fp.calls[0].before.Equal(fixed.AddDate(0, 0, -30)) {
		t.Fatalf("截止时间应按设置的 30 天：%+v", fp.calls)
	}
}

// 一次任务最多删 maxBatches 批，删不完留给明天。
func TestRetentionStopsAtMaxBatches(t *testing.T) {
	counts := make([]int64, maxBatches+5)
	for i := range counts {
		counts[i] = purgeBatch
	}
	fp := &fakePurger{counts: counts}
	if err := run(New(fp, nil)); err != nil {
		t.Fatal(err)
	}
	if len(fp.calls) != maxBatches {
		t.Fatalf("应停在 %d 批，实际 %d", maxBatches, len(fp.calls))
	}
}

func TestRetentionPurgeError(t *testing.T) {
	fp := &fakePurger{counts: []int64{purgeBatch, -1}}
	if err := run(New(fp, nil)); err == nil {
		t.Fatal("删除出错要报出来")
	}
	if len(fp.calls) != 2 {
		t.Fatalf("出错后不该接着删：%d 批", len(fp.calls))
	}
}

func TestPeriodicSingleRetentionJob(t *testing.T) {
	ps := New(&fakePurger{}, nil).Periodic()
	if len(ps) != 1 || ps[0].Type != TypeRetention || ps[0].Cronspec != "43 3 * * *" {
		t.Fatalf("定时任务不对：%+v", ps)
	}
}
