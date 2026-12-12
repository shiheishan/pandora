package service

// 节点在线升级分波次滚动编排、金丝雀烘烤推进、延迟回退熔断、排队不超时、重启续跑、断线不误熔断与手动取消的 PG18 集成测试。

import (
	"context"
	"database/sql"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	auditrepo "github.com/aegispanel/aegis/internal/module/audit/repo"
	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	fleetrepo "github.com/aegispanel/aegis/internal/module/fleet/repo"
	fleetsvc "github.com/aegispanel/aegis/internal/module/fleet/service"
	"github.com/aegispanel/aegis/internal/module/node/repo"
	"github.com/aegispanel/aegis/internal/pkg/crypto"
	"github.com/aegispanel/aegis/internal/pkg/testkit"
	"github.com/aegispanel/aegis/internal/pkg/tx"
)

type manualClock struct {
	mu  sync.Mutex
	cur time.Time
}

func newManualClock(t0 time.Time) *manualClock {
	return &manualClock{cur: t0}
}

func (c *manualClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cur
}

func (c *manualClock) Advance(d time.Duration) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cur = c.cur.Add(d)
	return c.cur
}

func createRollingServers(t *testing.T, e *invEnv, ctx context.Context, sess *fakeUpgradeSessions, prefix string, n int) []Server {
	t.Helper()
	regions := []string{"HK", "JP", "SG"}
	out := make([]Server, n)
	oldSHA := strings.Repeat("b", 64)
	for i := 0; i < n; i++ {
		srv := e.readyServer(t, ctx, fmt.Sprintf("%s-%02d", prefix, i))
		reg := regions[i%len(regions)]
		if err := e.exec(ctx, `UPDATE servers SET region_code = ? WHERE id = ?`, reg, srv.ID); err != nil {
			t.Fatal(err)
		}
		inf := upgradeOnlineInfo()
		inf.BinarySHA256 = &oldSHA
		sess.setOnline(srv.ID, inf)
		out[i] = srv
	}
	return out
}

func countBatchStatuses(t *testing.T, e *invEnv, ctx context.Context, batchID uuid.UUID) map[string]int {
	t.Helper()
	out := make(map[string]int)
	for _, st := range []string{
		fleetsvc.UpgradeQueued,
		fleetsvc.UpgradeSent,
		fleetsvc.UpgradeStaged,
		fleetsvc.UpgradeSucceeded,
		fleetsvc.UpgradeFailed,
		fleetsvc.UpgradeRolledBack,
		fleetsvc.UpgradeTimedOut,
		fleetsvc.UpgradeCancelled,
	} {
		var n int
		if err := e.row(ctx, `SELECT count(*) FROM server_instance_upgrades WHERE batch_id = ? AND status = ?`, batchID, st).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			out[st] = n
		}
	}
	return out
}

// 金丝雀烘烤推进测试：10 台滚动升级 → 初始 1 台 sent、9 台 queued；
// Wave 0 回报成功后第 60s 巡检仍不发 Wave 1（未满 90s 烘烤窗）；推进假时钟到 91s 后放行 Wave 1 的 4 台为 sent、剩余 5 台仍 queued。
func TestRollingWaveCanaryBakeAdvancement(t *testing.T) {
	e, ctx := newInvEnvCommitted(t)
	sess := e.upgradeSessions(t, ctx)
	targetSHA := upgradeDist(t, e.fleet)
	clk := newManualClock(time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC))
	e.fleet.UseClock(clk.Now)

	srvs := createRollingServers(t, e, ctx, sess, "bake", 10)
	ids := make([]uuid.UUID, len(srvs))
	for i, s := range srvs {
		ids[i] = s.ID
	}

	batch, err := e.fleet.RequestUpgrades(ctx, ids, nil)
	if err != nil {
		t.Fatal(err)
	}
	if batch.BatchID == nil {
		t.Fatal("10 台升级应启用滚动批次")
	}
	for i, r := range batch.Results {
		if !r.OK {
			t.Fatalf("results[%d] 应 OK: %+v", i, r)
		}
	}

	st := countBatchStatuses(t, e, ctx, *batch.BatchID)
	if st[fleetsvc.UpgradeSent] != 1 || st[fleetsvc.UpgradeQueued] != 9 {
		t.Fatalf("初始应 1 sent + 9 queued，得 %v", st)
	}
	if len(sess.commands()) != 1 {
		t.Fatalf("初始只应下发 1 条命令，得 %d", len(sess.commands()))
	}
	canaryServerID := sess.commands()[0].serverID

	// t = +10s：金丝雀机器新进程连上报目标 SHA → succeeded
	tDone := clk.Advance(10 * time.Second)
	if err := e.svc.RecordHello(ctx, canaryServerID, Hello{BinarySHA256: targetSHA}, tDone); err != nil {
		t.Fatal(err)
	}
	st = countBatchStatuses(t, e, ctx, *batch.BatchID)
	if st[fleetsvc.UpgradeSucceeded] != 1 || st[fleetsvc.UpgradeQueued] != 9 {
		t.Fatalf("金丝雀成功后应 1 succeeded + 9 queued，得 %v", st)
	}

	// 距金丝雀 finished_at 60s（未满 90s 烘烤窗）：巡检不放行 Wave 1
	clk.Advance(60 * time.Second)
	if _, err := e.svc.WatchUpgrades(ctx); err != nil {
		t.Fatal(err)
	}
	st = countBatchStatuses(t, e, ctx, *batch.BatchID)
	if st[fleetsvc.UpgradeSent] != 0 || st[fleetsvc.UpgradeQueued] != 9 {
		t.Fatalf("60s 烘烤期内不应放行 Wave 1，得 %v", st)
	}

	// 距金丝雀 finished_at 91s（已满 90s 烘烤窗）：巡检放行 Wave 1（4 台）
	clk.Advance(31 * time.Second)
	if _, err := e.svc.WatchUpgrades(ctx); err != nil {
		t.Fatal(err)
	}
	st = countBatchStatuses(t, e, ctx, *batch.BatchID)
	if st[fleetsvc.UpgradeSucceeded] != 1 || st[fleetsvc.UpgradeSent] != 4 || st[fleetsvc.UpgradeQueued] != 5 {
		t.Fatalf("91s 后应放行 Wave 1（4 sent + 5 queued），得 %v", st)
	}
	if len(sess.commands()) != 5 {
		t.Fatalf("累计应下发 1 + 4 = 5 条命令，得 %d", len(sess.commands()))
	}
}

// 延迟回退熔断测试：Wave 0 先通过 Hello 判了 succeeded，但在第 45s（90s 烘烤窗内）节点助手上报 RolledBack，
// 剩余 9 台 queued 立即全部变为 cancelled（reason_code = 'batch_aborted'），0 台被继续下发。
func TestRollingWaveDelayedRollbackAbortsBatch(t *testing.T) {
	e, ctx := newInvEnvCommitted(t)
	sess := e.upgradeSessions(t, ctx)
	targetSHA := upgradeDist(t, e.fleet)
	clk := newManualClock(time.Date(2026, 12, 12, 11, 0, 0, 0, time.UTC))
	e.fleet.UseClock(clk.Now)

	srvs := createRollingServers(t, e, ctx, sess, "abort", 10)
	ids := make([]uuid.UUID, len(srvs))
	for i, s := range srvs {
		ids[i] = s.ID
	}

	batch, err := e.fleet.RequestUpgrades(ctx, ids, nil)
	if err != nil {
		t.Fatal(err)
	}
	cmd0 := sess.commands()[0]

	// t = +5s：Hello 先判 succeeded
	tHello := clk.Advance(5 * time.Second)
	if err := e.svc.RecordHello(ctx, cmd0.serverID, Hello{BinarySHA256: targetSHA}, tHello); err != nil {
		t.Fatal(err)
	}

	// t = +45s（距 succeeded 40s，仍在 90s 金丝雀观察窗内）：助手确认超时回退并上报 RolledBack
	tRollback := clk.Advance(40 * time.Second)
	if err := e.svc.RecordUpgradeReport(ctx, cmd0.serverID, fleetsvc.UpgradeReport{
		JobID:      cmd0.cmd.JobID,
		Phase:      fleetsvc.UpgradePhaseRolledBack,
		ReasonCode: "confirm_timeout",
	}, tRollback); err != nil {
		t.Fatal(err)
	}

	st := countBatchStatuses(t, e, ctx, *batch.BatchID)
	if st[fleetsvc.UpgradeRolledBack] != 1 || st[fleetsvc.UpgradeCancelled] != 9 || st[fleetsvc.UpgradeQueued] != 0 {
		t.Fatalf("延迟回退后剩余 9 台应立即全部熔断为 cancelled，得 %v", st)
	}

	var badReasons int
	if err := e.row(ctx,
		`SELECT count(*) FROM server_instance_upgrades WHERE batch_id = ? AND status = 'cancelled' AND reason_code IS DISTINCT FROM ?`,
		*batch.BatchID, fleetsvc.UpgradeReasonBatchAborted,
	).Scan(&badReasons); err != nil {
		t.Fatal(err)
	}
	if badReasons != 0 {
		t.Fatalf("cancelled 行的 reason_code 应全为 batch_aborted，异常行数 %d", badReasons)
	}

	// 再过 120s 巡检也不应再下发任何命令
	clk.Advance(120 * time.Second)
	if _, err := e.svc.WatchUpgrades(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sess.commands()) != 1 {
		t.Fatalf("熔断后不应再向后续波次下发任何命令，总下发数 %d", len(sess.commands()))
	}
}

// queued 不参与超时：排队 30 分钟不被 WatchUpgrades 判 timed_out，且放行转为 sent 时重置 deadline_at。
func TestQueuedUpgradesDoNotTimeoutAfter30Minutes(t *testing.T) {
	e, ctx := newInvEnvCommitted(t)
	sess := e.upgradeSessions(t, ctx)
	targetSHA := upgradeDist(t, e.fleet)
	t0 := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	clk := newManualClock(t0)
	e.fleet.UseClock(clk.Now)

	srvs := createRollingServers(t, e, ctx, sess, "qwait", 5)
	ids := make([]uuid.UUID, len(srvs))
	for i, s := range srvs {
		ids[i] = s.ID
	}

	batch, err := e.fleet.RequestUpgrades(ctx, ids, nil)
	if err != nil {
		t.Fatal(err)
	}
	canaryID := sess.commands()[0].serverID

	// 延长 Wave 0 自身的 deadline 以模拟前序波次耗时或等待 30 分钟（不影响 queued 行原本的创建时间）
	if err := e.exec(ctx, `UPDATE server_instance_upgrades SET deadline_at = ? WHERE server_id = ?`, t0.Add(2*time.Hour), canaryID); err != nil {
		t.Fatal(err)
	}

	// 排队整整 30 分钟（远超 13 分钟 UpgradeDeadline）后跑超时巡检：queued 行绝不能被判 timed_out
	t30m := clk.Advance(30 * time.Minute)
	nTimedOut, err := e.svc.WatchUpgrades(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if nTimedOut != 0 {
		t.Fatalf("排队 30 分钟不应有任务被判超时，timed_out=%d", nTimedOut)
	}
	st := countBatchStatuses(t, e, ctx, *batch.BatchID)
	if st[fleetsvc.UpgradeQueued] != 4 || st[fleetsvc.UpgradeTimedOut] != 0 {
		t.Fatalf("30 分钟后 4 台排队任务应仍为 queued，得 %v", st)
	}

	// Wave 0 在 +30m 成功，再过 91s 放行 Wave 1：放行后的新 deadline_at 必须从放行时刻重新起算，随后巡检也不会误判超时
	if err := e.svc.RecordHello(ctx, canaryID, Hello{BinarySHA256: targetSHA}, t30m); err != nil {
		t.Fatal(err)
	}
	tRelease := clk.Advance(91 * time.Second)
	if _, err := e.svc.WatchUpgrades(ctx); err != nil {
		t.Fatal(err)
	}
	st = countBatchStatuses(t, e, ctx, *batch.BatchID)
	if st[fleetsvc.UpgradeSent] != 4 {
		t.Fatalf("Wave 1 应已放行 4 台为 sent，得 %v", st)
	}
	var minDeadline time.Time
	if err := e.row(ctx, `SELECT min(deadline_at) FROM server_instance_upgrades WHERE batch_id = ? AND status = 'sent'`, *batch.BatchID).Scan(&minDeadline); err != nil {
		t.Fatal(err)
	}
	if minDeadline.Before(tRelease.Add(fleetsvc.UpgradeDeadline - time.Second)) {
		t.Fatalf("放行时应重置 deadline_at >= %v，实际 %v", tRelease.Add(fleetsvc.UpgradeDeadline), minDeadline)
	}
	// 再过 5 分钟巡检：刚放行的 Wave 1 仍在有效期内，0 超时
	clk.Advance(5 * time.Minute)
	if n, err := e.svc.WatchUpgrades(ctx); err != nil || n != 0 {
		t.Fatalf("放行后 5 分钟不应超时：n=%d err=%v", n, err)
	}
}

// 面板重启续跑测试：推进只依赖库里状态，丢弃原 Service 实例后新建一套 Service，WatchUpgrades 能接着放下一波。
func TestRollingWaveResumesAfterPanelRestart(t *testing.T) {
	e, ctx := newInvEnvCommitted(t)
	sess1 := e.upgradeSessions(t, ctx)
	targetSHA := upgradeDist(t, e.fleet)
	clk := newManualClock(time.Date(2026, 12, 12, 13, 0, 0, 0, time.UTC))
	e.fleet.UseClock(clk.Now)

	srvs := createRollingServers(t, e, ctx, sess1, "restart", 6)
	ids := make([]uuid.UUID, len(srvs))
	for i, s := range srvs {
		ids[i] = s.ID
	}

	batch, err := e.fleet.RequestUpgrades(ctx, ids, nil)
	if err != nil {
		t.Fatal(err)
	}
	canaryID := sess1.commands()[0].serverID

	// Wave 0 在重启前已完成升级，但还没满 90s 烘烤窗
	tDone := clk.Advance(15 * time.Second)
	if err := e.svc.RecordHello(ctx, canaryID, Hello{BinarySHA256: targetSHA}, tDone); err != nil {
		t.Fatal(err)
	}

	// 模拟面板进程重启：基于同一个底层 DB 构造全新的 node.Service + fleet.Service + 会话管理器（没有任何旧内存状态）
	d2 := testkit.DB(t)
	master := make([]byte, 32)
	for i := range master {
		master[i] = 0x01
	}
	keys, err := crypto.NewKeys(base64.StdEncoding.EncodeToString(master))
	if err != nil {
		t.Fatal(err)
	}
	audit2, err := auditsvc.New(auditrepo.New(d2), keys)
	if err != nil {
		t.Fatal(err)
	}
	txm2 := tx.NewManager(d2)
	svc2 := New(repo.New(d2), txm2, audit2, nil)
	fleet2 := withFleet(svc2, fleetrepo.New(d2), txm2, audit2)
	fleet2.UseClock(clk.Now)
	upgradeDist(t, fleet2)

	sess2 := &fakeUpgradeSessions{
		info:   make(map[uuid.UUID][]fleetsvc.SessionUpgradeInfo),
		refuse: make(map[uuid.UUID]bool),
		ensure: func(uuid.UUID, uuid.UUID) {},
	}
	oldSHA := strings.Repeat("b", 64)
	for _, s := range srvs {
		inf := upgradeOnlineInfo()
		if s.ID == canaryID {
			inf.BinarySHA256 = &targetSHA
		} else {
			inf.BinarySHA256 = &oldSHA
		}
		sess2.setOnline(s.ID, inf)
	}
	svc2.UseSessions(sess2)

	// 时钟跨过 90s 烘烤窗，在新实例上调 WatchUpgrades：应从数据库状态续跑放行 Wave 1（4 台），剩余 1 台留作 Wave 2 queued
	clk.Advance(91 * time.Second)
	if _, err := svc2.WatchUpgrades(ctx); err != nil {
		t.Fatal(err)
	}
	st := countBatchStatuses(t, e, ctx, *batch.BatchID)
	if st[fleetsvc.UpgradeSucceeded] != 1 || st[fleetsvc.UpgradeSent] != 4 || st[fleetsvc.UpgradeQueued] != 1 {
		t.Fatalf("重启后 WatchUpgrades 应续跑放行 Wave 1（4 sent + 1 queued），得 %v", st)
	}
	if len(sess2.commands()) != 4 {
		t.Fatalf("新实例应向 Wave 1 下发 4 条升级命令，得 %d", len(sess2.commands()))
	}
}

// 下发时目标断线：该台标 not_connected 不算熔断，同波其余机器与后续波次照常推进。
func TestRollingWaveOfflineTargetDoesNotAbortBatch(t *testing.T) {
	e, ctx := newInvEnvCommitted(t)
	sess := e.upgradeSessions(t, ctx)
	targetSHA := upgradeDist(t, e.fleet)
	clk := newManualClock(time.Date(2026, 12, 12, 14, 0, 0, 0, time.UTC))
	e.fleet.UseClock(clk.Now)

	srvs := createRollingServers(t, e, ctx, sess, "offline", 6)
	ids := make([]uuid.UUID, len(srvs))
	for i, s := range srvs {
		ids[i] = s.ID
	}

	batch, err := e.fleet.RequestUpgrades(ctx, ids, nil)
	if err != nil {
		t.Fatal(err)
	}
	canaryID := sess.commands()[0].serverID

	// 查出一台属于 Wave 1 的服务器，在放行前让它断线（refuse 发送）
	var offlineWave1 uuid.UUID
	if err := e.row(ctx, `SELECT server_id FROM server_instance_upgrades WHERE batch_id = ? AND wave_index = 1 ORDER BY id LIMIT 1`, *batch.BatchID).Scan(&offlineWave1); err != nil {
		t.Fatal(err)
	}
	sess.setRefuse(offlineWave1)

	// Wave 0 成功并渡过 90s 烘烤窗
	tDone0 := clk.Advance(10 * time.Second)
	if err := e.svc.RecordHello(ctx, canaryID, Hello{BinarySHA256: targetSHA}, tDone0); err != nil {
		t.Fatal(err)
	}
	clk.Advance(91 * time.Second)
	if _, err := e.svc.WatchUpgrades(ctx); err != nil {
		t.Fatal(err)
	}

	// 断线的那台标 failed + not_connected，Wave 1 其余 3 台为 sent，Wave 2 的 1 台仍为 queued（未误触发熔断！）
	var offStatus, offReason sql.NullString
	if err := e.row(ctx, `SELECT status, reason_code FROM server_instance_upgrades WHERE batch_id = ? AND server_id = ?`, *batch.BatchID, offlineWave1).Scan(&offStatus, &offReason); err != nil {
		t.Fatal(err)
	}
	if offStatus.String != fleetsvc.UpgradeFailed || offReason.String != fleetsvc.UpgradeBlockNotConnected {
		t.Fatalf("断线机器应标 failed + not_connected，得 %s / %s", offStatus.String, offReason.String)
	}
	st := countBatchStatuses(t, e, ctx, *batch.BatchID)
	if st[fleetsvc.UpgradeSent] != 3 || st[fleetsvc.UpgradeQueued] != 1 || st[fleetsvc.UpgradeCancelled] != 0 {
		t.Fatalf("not_connected 不应触发熔断，应有 3 sent + 1 queued + 0 cancelled，得 %v", st)
	}

	// Wave 1 在线的 3 台全部成功，再过 31s 常规波间隔后，Wave 2 的最后 1 台照常放行
	tDone1 := clk.Advance(10 * time.Second)
	for _, sc := range sess.commands()[1:] {
		if err := e.svc.RecordHello(ctx, sc.serverID, Hello{BinarySHA256: targetSHA}, tDone1); err != nil {
			t.Fatal(err)
		}
	}
	clk.Advance(31 * time.Second)
	if _, err := e.svc.WatchUpgrades(ctx); err != nil {
		t.Fatal(err)
	}
	st = countBatchStatuses(t, e, ctx, *batch.BatchID)
	if st[fleetsvc.UpgradeQueued] != 0 || st[fleetsvc.UpgradeSent] != 1 {
		t.Fatalf("Wave 2 最后 1 台应照常放行为 sent，得 %v", st)
	}
}

// 管理员手动调用 CancelQueuedUpgrades 停止后续波次。
func TestCancelQueuedUpgrades(t *testing.T) {
	e, ctx := newInvEnvCommitted(t)
	sess := e.upgradeSessions(t, ctx)
	upgradeDist(t, e.fleet)

	srvs := createRollingServers(t, e, ctx, sess, "cancel", 5)
	ids := make([]uuid.UUID, len(srvs))
	for i, s := range srvs {
		ids[i] = s.ID
	}
	batch, err := e.fleet.RequestUpgrades(ctx, ids, nil)
	if err != nil {
		t.Fatal(err)
	}

	n, err := e.fleet.CancelQueuedUpgrades(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("应停止 4 台排队任务，得 %d", n)
	}
	st := countBatchStatuses(t, e, ctx, *batch.BatchID)
	if st[fleetsvc.UpgradeSent] != 1 || st[fleetsvc.UpgradeCancelled] != 4 || st[fleetsvc.UpgradeQueued] != 0 {
		t.Fatalf("已下发的 1 台不受影响，排队的 4 台应变为 cancelled，得 %v", st)
	}
}
