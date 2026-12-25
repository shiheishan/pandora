package service

import (
	"maps"
	"testing"
	"time"

	"github.com/google/uuid"
)

// 不活跃暂停读的流量：表里最早一行晚于窗口起点（被保留期清掉或还没攒够）时 covered=false，不能把缺的当 0；
// 窗口起点退到北京日零点，压缩进零点那一行的边界日流量照算。
func TestSubscriptionTrafficCoveringPG(t *testing.T) {
	e, ctx := newUsageEnv(t)
	f := newUsageFixture(t, ctx, e)
	e.mustExec(t, ctx, `DELETE FROM node_user_traffic_hourly`)
	ins := func(hour time.Time, sub any, up, down int64) {
		t.Helper()
		e.mustExec(t, ctx, `INSERT INTO node_user_traffic_hourly (hour_start, node_id, subscription_id, upload_bytes, download_bytes, billed_bytes)
			VALUES (?, ?, ?, ?, ?, 0)`, hour, f.n1, sub, up, down)
	}
	now := e.svc.now()
	from := e.hour.Add(-15*24*time.Hour + 30*time.Minute) // 不落在整点上
	d := from.In(usageLoc)
	dayStart := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, usageLoc).UTC()

	// 表空（新装、还没有流量上报）：min 是 NULL，要当没覆盖，不能报错（曾让后台「不活跃暂停」页回 500）
	if got, covered, err := e.svc.SubscriptionTrafficCovering(ctx, from, now); err != nil || covered || got != nil {
		t.Fatalf("表空应 covered=false、不报错：%v %v %v", got, covered, err)
	}

	// 只有近期的数据：覆盖不到窗口起点
	ins(e.hour, f.subA, 100, 0)
	ins(e.hour, f.subB, 3, 4)
	if got, covered, err := e.svc.SubscriptionTrafficCovering(ctx, from, now); err != nil || covered || got != nil {
		t.Fatalf("数据没覆盖窗口应 covered=false、不给结果：%v %v %v", got, covered, err)
	}

	// 边界那天已压缩进北京日零点那一行（早于 from）：算进来，也让数据刚好覆盖窗口
	ins(dayStart, f.subA, 200, 300)
	got, covered, err := e.svc.SubscriptionTrafficCovering(ctx, from, now)
	if err != nil || !covered {
		t.Fatalf("应 covered=true：%v %v", covered, err)
	}
	if got[f.subA] != 600 || got[f.subB] != 7 {
		t.Fatalf("subA=%d（要 600，漏了零点行是 100），subB=%d（要 7）", got[f.subA], got[f.subB])
	}
}

// 节点流量按给定时区切桶：同一个 UTC 日里跨过当地零点的两小时要分到两天；窗口左闭右开；给了节点只看它。
func TestNodeTrafficBucketsPG(t *testing.T) {
	e, ctx := newUsageEnv(t)
	f := newUsageFixture(t, ctx, e)
	ins := func(node uuid.UUID, at time.Time, up, down int64) {
		t.Helper()
		e.mustExec(t, ctx, `INSERT INTO node_traffic_hourly (node_id, hour_start, upload_bytes, download_bytes) VALUES (?, ?, ?, ?)`, node, at, up, down)
	}
	// 上海零点 = UTC 16:00。区间取当地 2031-03-31 与 04-01 两天
	from, to := time.Date(2031, 3, 30, 16, 0, 0, 0, time.UTC), time.Date(2031, 4, 1, 16, 0, 0, 0, time.UTC)
	ins(f.n1, from.Add(-time.Hour), 1_000_000, 0) // 前一天，不算
	ins(f.n1, from, 1, 10)
	ins(f.n1, from.Add(23*time.Hour), 2, 20) // 当地 03-31 23 点
	ins(f.n1, from.Add(24*time.Hour), 4, 40) // 当地 04-01 0 点，UTC 还是 03-31
	ins(f.n1, to, 1_000_000, 0)              // 后一天，不算
	ins(f.n2, from.Add(5*time.Hour), 7, 0)
	ins(f.n2, from.Add(6*time.Hour), 0, 0)

	read := func(unit string, node *uuid.UUID) map[string][2]int64 {
		t.Helper()
		rows, err := e.svc.NodeTrafficBuckets(ctx, from, to, unit, "Asia/Shanghai", node)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string][2]int64{}
		for _, r := range rows {
			who := "n1"
			if r.NodeID == f.n2 {
				who = "n2"
			}
			out[who+" "+r.At.Format("01-02T15")] = [2]int64{r.Upload, r.Download}
		}
		return out
	}
	want := func(name string, got, want map[string][2]int64) {
		t.Helper()
		if !maps.Equal(got, want) {
			t.Fatalf("%s：%v，要 %v", name, got, want)
		}
	}
	want("按天", read("day", nil), map[string][2]int64{"n1 03-31T00": {3, 30}, "n1 04-01T00": {4, 40}, "n2 03-31T00": {7, 0}})
	want("按月", read("month", nil), map[string][2]int64{"n1 03-01T00": {3, 30}, "n1 04-01T00": {4, 40}, "n2 03-01T00": {7, 0}})
	want("按小时、单个节点", read("hour", &f.n2), map[string][2]int64{"n2 03-31T05": {7, 0}})

	oldest, ok, err := e.svc.OldestNodeTraffic(ctx, &f.n2)
	if err != nil || !ok || !oldest.Equal(from.Add(5*time.Hour)) {
		t.Fatalf("n2 最早 %v %v %v", oldest, ok, err)
	}
	none := uuid.New()
	if _, ok, err = e.svc.OldestNodeTraffic(ctx, &none); err != nil || ok {
		t.Fatalf("没有流量的节点应 ok=false：%v %v", ok, err)
	}
}
