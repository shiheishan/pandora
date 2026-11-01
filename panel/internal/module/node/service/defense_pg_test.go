package service

// 防御上报入账（defense.go）的 PostgreSQL 集成测试。

import (
	"errors"
	"net/netip"
	"testing"
	"time"
)

func defReport(e *trafficEnv, boot string, seq uint64, buckets ...DefenseBucket) DefenseReport {
	now := e.svc.now()
	return DefenseReport{
		BootID: boot, BatchSeq: seq, WindowStart: now.Add(-time.Minute), WindowEnd: now,
		Buckets: buckets, Stats: DefenseStats{Mode: "monitor", TrackedSources: 7, Tarpitted: 3},
	}
}

func defBucket(e *trafficEnv, src string, scen int, count uint32, inbound string) DefenseBucket {
	now := e.svc.now()
	return DefenseBucket{Source: netip.MustParseAddr(src), Scenario: scen, Count: count, Inbound: inbound,
		FirstAt: now.Add(-50 * time.Second), LastAt: now.Add(-10 * time.Second), Level: 2}
}

// 入账：来源按设备键规整、同键合并、无效项丢弃；小时汇总与状态同时写入。
func TestIngestDefenseStoresAndMergesPG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	server := seedTrafficServer(t, ctx, e)
	r := defReport(e, "boot-1", 1,
		defBucket(e, "203.0.113.9", 6, 5, "n1"),
		defBucket(e, "203.0.113.9", 6, 2, "n1"),        // 同键合并
		defBucket(e, "::ffff:203.0.113.9", 7, 1, "n1"), // v4 映射写法归到同一来源，换场景
		defBucket(e, "2001:db8:1:2::5", 2, 4, ""),      // IPv6 规整为 /64
		defBucket(e, "2001:db8:1:2::9", 2, 6, ""),      // 同一 /64，合并
		defBucket(e, "198.51.100.1", 99, 1, "n1"),      // 场景越界，丢弃
		defBucket(e, "198.51.100.2", 6, 0, "n1"),       // 零计数，丢弃
		DefenseBucket{Scenario: 6, Count: 1},           // 无效来源，丢弃
	)
	if err := e.svc.IngestDefense(ctx, server, r); err != nil {
		t.Fatalf("IngestDefense: %v", err)
	}
	if n := e.count(t, ctx, `SELECT count(*) FROM node_defense_events WHERE server_id = ?`, server); n != 3 {
		t.Fatalf("应有 3 行（203.0.113.9×2 个场景、2001:db8:1:2::/64×1），得 %d", n)
	}
	if n := e.count(t, ctx, `SELECT event_count FROM node_defense_events WHERE server_id = ? AND source = '203.0.113.9' AND scenario = 6`, server); n != 7 {
		t.Fatalf("同键应合并成 7，得 %d", n)
	}
	if n := e.count(t, ctx, `SELECT event_count FROM node_defense_events WHERE server_id = ? AND scenario = 2`, server); n != 10 {
		t.Fatalf("同一 /64 应合并成 10，得 %d", n)
	}
	var src string
	if err := e.row(ctx, `SELECT host(source) FROM node_defense_events WHERE server_id = ? AND scenario = 2`, server).Scan(&src); err != nil || src != "2001:db8:1:2::" {
		t.Fatalf("IPv6 应存 /64 前缀地址，得 %q %v", src, err)
	}
	if n := e.count(t, ctx, `SELECT sum(event_count) FROM node_defense_hourly WHERE server_id = ?`, server); n != 18 {
		t.Fatalf("小时汇总应累计 18，得 %d", n)
	}
	var mode string
	var tracked int64
	if err := e.row(ctx, `SELECT mode, tracked_sources FROM node_defense_status WHERE server_id = ?`, server).Scan(&mode, &tracked); err != nil || mode != "monitor" || tracked != 7 {
		t.Fatalf("状态不对：%q %d %v", mode, tracked, err)
	}
}

// 内核层状态码：认识的码原样存、空串（旧节点没报）保留、不认识的存成 unknown，并能经总览读回来。
func TestIngestDefenseKernelFWCodePG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	server := seedTrafficServer(t, ctx, e)
	for i, c := range []struct{ sent, want string }{
		{"ok", "ok"}, {"helper_error", "helper_error"}, {"", ""}, {"<script>x</script>", "unknown"}, {"OK", "unknown"},
	} {
		r := defReport(e, "boot-k", uint64(i+1), defBucket(e, "203.0.113.9", 6, 1, "n1"))
		r.Stats.KernelFW, r.Stats.KernelFWScanFlags = c.sent, uint64(10+i)
		if err := e.svc.IngestDefense(ctx, server, r); err != nil {
			t.Fatalf("IngestDefense: %v", err)
		}
		var code string
		var flags int64
		if err := e.row(ctx, `SELECT kernel_fw, kernel_fw_scan_flags FROM node_defense_status WHERE server_id = ?`, server).Scan(&code, &flags); err != nil || code != c.want || flags != int64(10+i) {
			t.Fatalf("发 %q 应存 %q，得 %q（flags %d）%v", c.sent, c.want, code, flags, err)
		}
	}
	ov, err := e.svc.DefenseOverview(ctx, 24)
	if err != nil || len(ov.Servers) != 1 || ov.Servers[0].KernelFW != "unknown" || ov.Servers[0].KernelFWScanFlags != 14 {
		t.Fatalf("总览应读回最后一份：%+v %v", ov.Servers, err)
	}
}

// 幂等：同一 (服务器, boot_id, batch_seq) 重发不重复计数；换批次号才累加。
func TestIngestDefenseIsIdempotentPG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	server := seedTrafficServer(t, ctx, e)
	r := defReport(e, "boot-1", 1, defBucket(e, "203.0.113.9", 6, 5, "n1"))
	for i := 0; i < 3; i++ {
		if err := e.svc.IngestDefense(ctx, server, r); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.count(t, ctx, `SELECT sum(event_count) FROM node_defense_hourly WHERE server_id = ?`, server); n != 5 {
		t.Fatalf("重发三次仍应是 5，得 %d", n)
	}
	if n := e.count(t, ctx, `SELECT count(*) FROM node_defense_batches WHERE server_id = ?`, server); n != 1 {
		t.Fatalf("批次登记应只有 1 条，得 %d", n)
	}
	if err := e.svc.IngestDefense(ctx, server, defReport(e, "boot-1", 2, defBucket(e, "203.0.113.9", 6, 4, "n1"))); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, ctx, `SELECT sum(event_count) FROM node_defense_hourly WHERE server_id = ?`, server); n != 9 {
		t.Fatalf("新批次应累加到 9，得 %d", n)
	}
	// 节点重启换了 boot_id，批次号从 1 重新开始，不能被当成重发。
	if err := e.svc.IngestDefense(ctx, server, defReport(e, "boot-2", 1, defBucket(e, "203.0.113.9", 6, 1, "n1"))); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, ctx, `SELECT sum(event_count) FROM node_defense_hourly WHERE server_id = ?`, server); n != 10 {
		t.Fatalf("新进程的第 1 批应累加到 10，得 %d", n)
	}
}

// 不合规的整份拒收：缺 boot_id / 批次号为 0 / 窗口太旧或在未来 / 桶数超限。
func TestIngestDefenseRejectsInvalidPG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	server := seedTrafficServer(t, ctx, e)
	now := e.svc.now()
	ok := defReport(e, "boot-1", 1, defBucket(e, "203.0.113.9", 6, 1, "n1"))
	cases := map[string]func(r *DefenseReport){
		"no boot id":   func(r *DefenseReport) { r.BootID = "" },
		"long boot id": func(r *DefenseReport) { r.BootID = string(make([]byte, 65)) },
		"zero seq":     func(r *DefenseReport) { r.BatchSeq = 0 },
		"too old":      func(r *DefenseReport) { r.WindowEnd = now.Add(-73 * time.Hour) },
		"future":       func(r *DefenseReport) { r.WindowEnd = now.Add(time.Hour) },
		"no window":    func(r *DefenseReport) { r.WindowEnd = time.Time{} },
		"too many": func(r *DefenseReport) {
			r.Buckets = make([]DefenseBucket, DefenseMaxBuckets+1)
		},
	}
	for name, mutate := range cases {
		r := ok
		mutate(&r)
		if err := e.svc.IngestDefense(ctx, server, r); !errors.Is(err, ErrDefenseReportInvalid) {
			t.Errorf("%s: 应拒收，得 %v", name, err)
		}
	}
	if n := e.count(t, ctx, `SELECT count(*) FROM node_defense_batches WHERE server_id = ?`, server); n != 0 {
		t.Fatalf("被拒的报告不该留下任何批次，得 %d", n)
	}
}

// 时间夹取：节点报的时间超出 [now-72h, now+10min] 的被夹进范围，不会把小时汇总写到很久以前或未来。
func TestIngestDefenseClampsTimesPG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	server := seedTrafficServer(t, ctx, e)
	now := e.svc.now()
	b := defBucket(e, "203.0.113.9", 6, 1, "n1")
	b.FirstAt, b.LastAt = now.Add(-400*time.Hour), now.Add(48*time.Hour)
	if err := e.svc.IngestDefense(ctx, server, defReport(e, "boot-1", 1, b)); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, ctx, `SELECT count(*) FROM node_defense_events WHERE server_id = ? AND first_at >= ? AND last_at <= ?`,
		server, now.Add(-72*time.Hour-time.Second), now.Add(10*time.Minute+time.Second)); n != 1 {
		t.Fatalf("时间应被夹进允许范围")
	}
	if n := e.count(t, ctx, `SELECT count(*) FROM node_defense_hourly WHERE server_id = ? AND hour_start <= ?`, server, now.Add(10*time.Minute)); n != 1 {
		t.Fatalf("小时汇总不该落在未来")
	}
}

// 同一小时的多批累加，最高级别取大、认证标记取或；UDP 观察只在全部批次都是观察时才保持为真。
func TestIngestDefenseHourlyAggregatesPG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	server := seedTrafficServer(t, ctx, e)
	a := defBucket(e, "203.0.113.9", 6, 2, "n1")
	a.Level = 1
	a.ObserveOnly = true
	b := defBucket(e, "203.0.113.9", 6, 3, "n1")
	b.Level = 3
	b.Authenticated = true
	if err := e.svc.IngestDefense(ctx, server, defReport(e, "boot-1", 1, a)); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.IngestDefense(ctx, server, defReport(e, "boot-1", 2, b)); err != nil {
		t.Fatal(err)
	}
	var count, level int64
	var auth, observe bool
	if err := e.row(ctx, `SELECT event_count, max_level, authenticated, observe_only FROM node_defense_hourly WHERE server_id = ?`, server).Scan(&count, &level, &auth, &observe); err != nil {
		t.Fatal(err)
	}
	if count != 5 || level != 3 || !auth || observe {
		t.Fatalf("小时汇总不对：count=%d level=%d auth=%v observe=%v", count, level, auth, observe)
	}
}

// 保留期：原始行与批次 3 天、小时汇总 30 天，分别按各自的截止时间清。
func TestPurgeDefenseRetentionPG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	server := seedTrafficServer(t, ctx, e)
	now := e.svc.now()
	if err := e.svc.IngestDefense(ctx, server, defReport(e, "boot-1", 1, defBucket(e, "203.0.113.9", 6, 5, "n1"))); err != nil {
		t.Fatal(err)
	}
	// 把这批的入库时间改成 4 天前，把小时汇总改成 31 天前。
	e.mustExec(t, ctx, `UPDATE node_defense_batches SET received_at = ? WHERE server_id = ?`, now.AddDate(0, 0, -4), server)
	e.mustExec(t, ctx, `UPDATE node_defense_events SET received_at = ? WHERE server_id = ?`, now.AddDate(0, 0, -4), server)
	e.mustExec(t, ctx, `UPDATE node_defense_hourly SET hour_start = ? WHERE server_id = ?`, now.AddDate(0, 0, -31).Truncate(time.Hour), server)

	purge := func(table string) int64 {
		t.Helper()
		n, err := e.svc.PurgeRetention(ctx, table, now, 100)
		if err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		return n
	}
	if purge("node_defense_events") != 1 || purge("node_defense_batches") != 1 || purge("node_defense_hourly") != 1 {
		t.Fatal("过期的原始行、批次、小时汇总各应清掉 1 行")
	}
	if n := e.count(t, ctx, `SELECT (SELECT count(*) FROM node_defense_events) + (SELECT count(*) FROM node_defense_batches) + (SELECT count(*) FROM node_defense_hourly)`); n != 0 {
		t.Fatalf("应清空，得 %d", n)
	}

	// 没过期的不动：2 天前的原始行、29 天前的小时汇总。
	if err := e.svc.IngestDefense(ctx, server, defReport(e, "boot-1", 2, defBucket(e, "203.0.113.9", 6, 5, "n1"))); err != nil {
		t.Fatal(err)
	}
	e.mustExec(t, ctx, `UPDATE node_defense_batches SET received_at = ? WHERE server_id = ?`, now.AddDate(0, 0, -2), server)
	e.mustExec(t, ctx, `UPDATE node_defense_events SET received_at = ? WHERE server_id = ?`, now.AddDate(0, 0, -2), server)
	e.mustExec(t, ctx, `UPDATE node_defense_hourly SET hour_start = ? WHERE server_id = ?`, now.AddDate(0, 0, -29).Truncate(time.Hour), server)
	if purge("node_defense_events") != 0 || purge("node_defense_batches") != 0 || purge("node_defense_hourly") != 0 {
		t.Fatal("没过期的不该被清")
	}
}

// 防御统计只保留最新的一份，较旧的报告不覆盖；同一进程的丢桶数累加，换进程重新计。
func TestUpsertDefenseStatusKeepsNewestPG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	server := seedTrafficServer(t, ctx, e)
	r1 := defReport(e, "boot-1", 1, defBucket(e, "203.0.113.9", 6, 1, "n1"))
	r1.DroppedBuckets = 4
	r2 := defReport(e, "boot-1", 2, defBucket(e, "203.0.113.9", 6, 1, "n1"))
	r2.DroppedBuckets = 6
	r2.Stats.Mode = "enforce"
	if err := e.svc.IngestDefense(ctx, server, r1); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.IngestDefense(ctx, server, r2); err != nil {
		t.Fatal(err)
	}
	var dropped int64
	var mode string
	if err := e.row(ctx, `SELECT dropped_buckets, mode FROM node_defense_status WHERE server_id = ?`, server).Scan(&dropped, &mode); err != nil || dropped != 10 || mode != "enforce" {
		t.Fatalf("同一进程丢桶数应累加：%d %q %v", dropped, mode, err)
	}
	r3 := defReport(e, "boot-2", 1, defBucket(e, "203.0.113.9", 6, 1, "n1"))
	r3.DroppedBuckets = 1
	if err := e.svc.IngestDefense(ctx, server, r3); err != nil {
		t.Fatal(err)
	}
	if err := e.row(ctx, `SELECT dropped_buckets FROM node_defense_status WHERE server_id = ?`, server).Scan(&dropped); err != nil || dropped != 1 {
		t.Fatalf("换进程应重新计：%d %v", dropped, err)
	}
}

// 先后两份报告的处理顺序和它们的时间相反（两个事务并发提交时会发生）：较旧的那份不能把统计覆盖回去。
func TestUpsertDefenseStatusOlderReportDoesNotOverwritePG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	server := seedTrafficServer(t, ctx, e)
	base := e.svc.now()

	e.svc.now = func() time.Time { return base.Add(2 * time.Minute) }
	newer := defReport(e, "boot-1", 2, defBucket(e, "203.0.113.9", 6, 1, "n1"))
	newer.Stats.Mode = "enforce"
	newer.Stats.Tarpitted = 50
	if err := e.svc.IngestDefense(ctx, server, newer); err != nil {
		t.Fatal(err)
	}

	e.svc.now = func() time.Time { return base }
	older := defReport(e, "boot-1", 1, defBucket(e, "203.0.113.9", 6, 1, "n1"))
	older.Stats.Mode = "monitor"
	older.Stats.Tarpitted = 5
	if err := e.svc.IngestDefense(ctx, server, older); err != nil {
		t.Fatal(err)
	}

	var mode string
	var tarpitted int64
	if err := e.row(ctx, `SELECT mode, tarpitted FROM node_defense_status WHERE server_id = ?`, server).Scan(&mode, &tarpitted); err != nil {
		t.Fatal(err)
	}
	if mode != "enforce" || tarpitted != 50 {
		t.Fatalf("较旧的报告覆盖了较新的统计：mode=%q tarpitted=%d", mode, tarpitted)
	}
	// 但较旧的那份事件照常入账（批次不同，不是重发）。
	if n := e.count(t, ctx, `SELECT count(*) FROM node_defense_batches WHERE server_id = ?`, server); n != 2 {
		t.Fatalf("两份批次都应入账，得 %d", n)
	}
}
