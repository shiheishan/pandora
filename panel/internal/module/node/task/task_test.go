package task

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/pkg/jobs"
	"github.com/hibiken/asynq"
)

type purgeCall struct {
	table string
	batch int
}

type fakeSvc struct {
	calls []purgeCall

	// returns 按调用顺序脚本化返回值；超出长度则返回 0。
	returns  []int64
	purgeErr error

	rechecks   int
	recheckErr error

	resets       int
	grantExpires int
	resetRet     int
	resetErr     error

	echPurges   int
	echPurgeRet int64
	echPurgeErr error

	watches  int
	watchRet int
	watchErr error

	intelRefreshes int
	intelErr       error

	listRefreshes int
	listsErr      error

	publishes  int
	publishRet service.PublishResult
	publishErr error

	decides   int
	decideRet service.DecideResult
	decideErr error

	crowdsecSyncs int
	crowdsecErr   error

	alertRuns int
	alertRet  service.DefenseAlertResult
	alertErr  error

	dailyRuns int

	compactRuns int
	compactErr  error
	dailyErr    error
}

func (f *fakeSvc) CompactHistory(_ context.Context) (service.CompactResult, error) {
	f.compactRuns++
	return service.CompactResult{MetricsThinned: 5}, f.compactErr
}

func (f *fakeSvc) RollupDefenseDaily(_ context.Context) (int64, error) {
	f.dailyRuns++
	return 3, f.dailyErr
}

func (f *fakeSvc) EvaluateDefenseAlerts(_ context.Context) (service.DefenseAlertResult, error) {
	f.alertRuns++
	return f.alertRet, f.alertErr
}

func (f *fakeSvc) PublishDefenseRules(_ context.Context) (service.PublishResult, error) {
	f.publishes++
	return f.publishRet, f.publishErr
}

func (f *fakeSvc) DecideDefense(_ context.Context) (service.DecideResult, error) {
	f.decides++
	return f.decideRet, f.decideErr
}

func (f *fakeSvc) RefreshIPLists(_ context.Context) (int, error) {
	f.listRefreshes++
	return 0, f.listsErr
}

func (f *fakeSvc) RefreshIPIntel(_ context.Context) (bool, error) {
	f.intelRefreshes++
	return f.intelErr == nil, f.intelErr
}

func (f *fakeSvc) PurgeRetention(_ context.Context, table string, now time.Time, batch int) (int64, error) {
	f.calls = append(f.calls, purgeCall{table: table, batch: batch})
	if f.purgeErr != nil {
		return 0, f.purgeErr
	}
	i := len(f.calls) - 1
	if i < len(f.returns) {
		return f.returns[i], nil
	}
	return 0, nil
}

func (f *fakeSvc) RecheckStrictDevices(_ context.Context) error {
	f.rechecks++
	return f.recheckErr
}

func (f *fakeSvc) ExpireGrants(_ context.Context) (int64, error) {
	f.grantExpires++
	return 0, nil
}

func (f *fakeSvc) ResetDueNodeTraffic(_ context.Context) (int, error) {
	f.resets++
	if f.resetErr != nil {
		return 0, f.resetErr
	}
	return f.resetRet, nil
}

func (f *fakeSvc) PurgeRetiredECHKeys(_ context.Context) (int64, error) {
	f.echPurges++
	if f.echPurgeErr != nil {
		return 0, f.echPurgeErr
	}
	return f.echPurgeRet, nil
}

func (f *fakeSvc) WatchUpgrades(_ context.Context) (int, error) {
	f.watches++
	if f.watchErr != nil {
		return 0, f.watchErr
	}
	return f.watchRet, nil
}

func optsOf(p []asynq.Option) (queue string, retry int, unique, timeout time.Duration) {
	retry = -1
	for _, o := range p {
		switch o.Type() {
		case asynq.QueueOpt:
			queue = o.Value().(string)
		case asynq.MaxRetryOpt:
			retry = o.Value().(int)
		case asynq.UniqueOpt:
			unique = o.Value().(time.Duration)
		case asynq.TimeoutOpt:
			timeout = o.Value().(time.Duration)
		}
	}
	return
}

func TestPeriodicSchedule(t *testing.T) {
	ps := New(&fakeSvc{}).Periodic()
	if len(ps) != 14 {
		t.Fatalf("periodic: got %d want 14", len(ps))
	}
	e := ps[0]
	if e.Type != TypeRetention || e.Cronspec != "44 3 * * *" {
		t.Fatalf("retention periodic = %+v", e)
	}
	queue, retry, unique, timeout := optsOf(e.Opts)
	if queue != "low" || retry != 0 || unique != 23*time.Hour || timeout != 10*time.Minute {
		t.Fatalf("retention opts: queue=%q retry=%d unique=%v timeout=%v", queue, retry, unique, timeout)
	}

	e = ps[1]
	if e.Type != TypeDevicesStrict || e.Cronspec != "@every 1m" {
		t.Fatalf("devices strict periodic = %+v", e)
	}
	queue, retry, unique, timeout = optsOf(e.Opts)
	if queue != "low" || retry != 0 || unique != 50*time.Second || timeout != 30*time.Second {
		t.Fatalf("devices strict opts: queue=%q retry=%d unique=%v timeout=%v", queue, retry, unique, timeout)
	}
	if unique >= time.Minute {
		t.Fatalf("unique %v should be < 1m", unique)
	}

	e = ps[2]
	if e.Type != TypeTrafficReset || e.Cronspec != "@every 5m" {
		t.Fatalf("traffic reset periodic = %+v", e)
	}
	queue, retry, unique, timeout = optsOf(e.Opts)
	if queue != "low" || retry != 0 || unique != 4*time.Minute || timeout != 1*time.Minute {
		t.Fatalf("traffic reset opts: queue=%q retry=%d unique=%v timeout=%v", queue, retry, unique, timeout)
	}
	if unique >= 5*time.Minute {
		t.Fatalf("unique %v should be < 5m", unique)
	}

	e = ps[3]
	if e.Type != TypeECHPurge || e.Cronspec != "@every 1h" {
		t.Fatalf("ech purge periodic = %+v", e)
	}
	queue, retry, unique, timeout = optsOf(e.Opts)
	if queue != "low" || retry != 0 || unique != 50*time.Minute || timeout != 1*time.Minute {
		t.Fatalf("ech purge opts: queue=%q retry=%d unique=%v timeout=%v", queue, retry, unique, timeout)
	}

	e = ps[4]
	if e.Type != TypeUpgradeWatch || e.Cronspec != "@every 1m" {
		t.Fatalf("upgrade watch periodic = %+v", e)
	}
	queue, retry, unique, timeout = optsOf(e.Opts)
	if queue != "low" || retry != 0 || unique != 50*time.Second || timeout != 30*time.Second {
		t.Fatalf("upgrade watch opts: queue=%q retry=%d unique=%v timeout=%v", queue, retry, unique, timeout)
	}

	e = ps[5]
	if e.Type != TypeIPIntelRefresh || e.Cronspec != "@every 1h" {
		t.Fatalf("ip intel refresh periodic = %+v", e)
	}
	queue, retry, unique, timeout = optsOf(e.Opts)
	if queue != "low" || retry != 0 || unique != 50*time.Minute || timeout != 5*time.Minute {
		t.Fatalf("ip intel refresh opts: queue=%q retry=%d unique=%v timeout=%v", queue, retry, unique, timeout)
	}
	if unique >= time.Hour {
		t.Fatalf("unique %v should be < 1h", unique)
	}
}

func TestIPIntelRefreshCallsServiceAndWrapsError(t *testing.T) {
	fp := &fakeSvc{}
	mod := New(fp)
	if err := mod.ipIntelRefresh(context.Background(), asynq.NewTask(TypeIPIntelRefresh, nil)); err != nil || fp.intelRefreshes != 1 {
		t.Fatalf("refresh: err=%v calls=%d", err, fp.intelRefreshes)
	}
	sentinel := errors.New("source down")
	fp = &fakeSvc{intelErr: sentinel}
	err := New(fp).ipIntelRefresh(context.Background(), asynq.NewTask(TypeIPIntelRefresh, nil))
	if !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is: %v", err)
	}
}

func TestIPListsRefreshScheduleAndWrapsError(t *testing.T) {
	var e *jobs.Periodic
	ps := New(&fakeSvc{}).Periodic()
	for i := range ps {
		if ps[i].Type == TypeIPListsRefresh {
			e = &ps[i]
		}
	}
	if e == nil || e.Cronspec != "@every 6h" {
		t.Fatalf("ip lists refresh periodic = %+v", e)
	}
	queue, retry, unique, timeout := optsOf(e.Opts)
	if queue != "low" || retry != 0 || unique != 5*time.Hour || timeout != 5*time.Minute {
		t.Fatalf("ip lists refresh opts: queue=%q retry=%d unique=%v timeout=%v", queue, retry, unique, timeout)
	}
	fp := &fakeSvc{}
	if err := New(fp).ipListsRefresh(context.Background(), asynq.NewTask(TypeIPListsRefresh, nil)); err != nil || fp.listRefreshes != 1 {
		t.Fatalf("refresh: err=%v calls=%d", err, fp.listRefreshes)
	}
	sentinel := errors.New("tor list down")
	err := New(&fakeSvc{listsErr: sentinel}).ipListsRefresh(context.Background(), asynq.NewTask(TypeIPListsRefresh, nil))
	if !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is: %v", err)
	}
}

func TestRetentionVisitsAllTablesInOrder(t *testing.T) {
	fp := &fakeSvc{returns: make([]int64, len(service.RetentionTables))}
	mod := New(fp)
	mod.now = func() time.Time { return time.Date(2026, 3, 1, 3, 41, 0, 0, time.UTC) }

	if err := mod.retention(context.Background(), asynq.NewTask(TypeRetention, nil)); err != nil {
		t.Fatalf("retention: %v", err)
	}
	if len(fp.calls) != len(service.RetentionTables) {
		t.Fatalf("calls=%d want %d", len(fp.calls), len(service.RetentionTables))
	}
	for i, table := range service.RetentionTables {
		if fp.calls[i].table != table {
			t.Fatalf("call %d table=%q want %q", i, fp.calls[i].table, table)
		}
		if fp.calls[i].batch != purgeBatch {
			t.Fatalf("call %d batch=%d want %d", i, fp.calls[i].batch, purgeBatch)
		}
	}
}

func TestRetentionBatchesUntilPartial(t *testing.T) {
	// 第一张表两批满额，第三批不足；其余表各一批。
	returns := []int64{int64(purgeBatch), int64(purgeBatch), 3}
	for i := 3; i < len(service.RetentionTables); i++ {
		returns = append(returns, 0)
	}
	fp := &fakeSvc{returns: returns}
	mod := New(fp)
	mod.now = func() time.Time { return time.Unix(0, 0) }

	if err := mod.retention(context.Background(), asynq.NewTask(TypeRetention, nil)); err != nil {
		t.Fatalf("retention: %v", err)
	}
	if len(fp.calls) != len(service.RetentionTables)+2 {
		t.Fatalf("calls=%d want %d", len(fp.calls), len(service.RetentionTables)+2)
	}
	for i := 0; i < 3; i++ {
		if fp.calls[i].table != service.RetentionTables[0] {
			t.Fatalf("batch %d table=%q", i, fp.calls[i].table)
		}
	}
	if fp.calls[3].table != service.RetentionTables[1] {
		t.Fatalf("fourth call table=%q want %q", fp.calls[3].table, service.RetentionTables[1])
	}
}

func TestRetentionErrorWrapped(t *testing.T) {
	sentinel := errors.New("db down")
	fp := &fakeSvc{purgeErr: sentinel}
	mod := New(fp)
	mod.now = func() time.Time { return time.Unix(0, 0) }

	err := mod.retention(context.Background(), asynq.NewTask(TypeRetention, nil))
	if err == nil {
		t.Fatal("want error")
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is: %v", err)
	}
	if len(fp.calls) != 1 {
		t.Fatalf("calls=%d want 1", len(fp.calls))
	}
}

func TestDevicesStrictCallsService(t *testing.T) {
	fp := &fakeSvc{}
	mod := New(fp)
	if err := mod.devicesStrict(context.Background(), asynq.NewTask(TypeDevicesStrict, nil)); err != nil {
		t.Fatalf("devicesStrict: %v", err)
	}
	if fp.rechecks != 1 {
		t.Fatalf("rechecks=%d want 1", fp.rechecks)
	}
}

func TestDevicesStrictErrorWrapped(t *testing.T) {
	sentinel := errors.New("recheck failed")
	fp := &fakeSvc{recheckErr: sentinel}
	mod := New(fp)
	err := mod.devicesStrict(context.Background(), asynq.NewTask(TypeDevicesStrict, nil))
	if err == nil {
		t.Fatal("want error")
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is: %v", err)
	}
}

func TestTrafficResetCallsService(t *testing.T) {
	fp := &fakeSvc{resetRet: 5}
	mod := New(fp)
	if err := mod.trafficReset(context.Background(), asynq.NewTask(TypeTrafficReset, nil)); err != nil {
		t.Fatalf("trafficReset: %v", err)
	}
	if fp.resets != 1 {
		t.Fatalf("resets=%d want 1", fp.resets)
	}
}

func TestTrafficResetErrorWrapped(t *testing.T) {
	sentinel := errors.New("reset failed")
	fp := &fakeSvc{resetErr: sentinel}
	mod := New(fp)
	err := mod.trafficReset(context.Background(), asynq.NewTask(TypeTrafficReset, nil))
	if err == nil {
		t.Fatal("want error")
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is: %v", err)
	}
}

func TestECHPurgeCallsService(t *testing.T) {
	fp := &fakeSvc{echPurgeRet: 2}
	mod := New(fp)
	if err := mod.echPurge(context.Background(), asynq.NewTask(TypeECHPurge, nil)); err != nil {
		t.Fatalf("echPurge: %v", err)
	}
	if fp.echPurges != 1 {
		t.Fatalf("echPurges=%d want 1", fp.echPurges)
	}
}

func TestECHPurgeErrorWrapped(t *testing.T) {
	sentinel := errors.New("purge failed")
	fp := &fakeSvc{echPurgeErr: sentinel}
	mod := New(fp)
	err := mod.echPurge(context.Background(), asynq.NewTask(TypeECHPurge, nil))
	if err == nil {
		t.Fatal("want error")
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is: %v", err)
	}
}

func TestUpgradeWatchCallsService(t *testing.T) {
	fp := &fakeSvc{watchRet: 3}
	mod := New(fp)
	if err := mod.upgradeWatch(context.Background(), asynq.NewTask(TypeUpgradeWatch, nil)); err != nil {
		t.Fatalf("upgradeWatch: %v", err)
	}
	if fp.watches != 1 {
		t.Fatalf("watches=%d want 1", fp.watches)
	}
}

func TestUpgradeWatchErrorWrapped(t *testing.T) {
	sentinel := errors.New("watch failed")
	fp := &fakeSvc{watchErr: sentinel}
	mod := New(fp)
	err := mod.upgradeWatch(context.Background(), asynq.NewTask(TypeUpgradeWatch, nil))
	if err == nil {
		t.Fatal("want error")
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is: %v", err)
	}
}

func TestDefensePeriodicsAndHandlers(t *testing.T) {
	ps := New(&fakeSvc{}).Periodic()
	find := func(typ string) jobs.Periodic {
		for _, p := range ps {
			if p.Type == typ {
				return p
			}
		}
		t.Fatalf("没有 %s 的定时声明", typ)
		return jobs.Periodic{}
	}
	pub, dec := find(TypeDefensePublish), find(TypeDefenseDecide)
	if pub.Cronspec != "@every 1m" || dec.Cronspec != "@every 5m" {
		t.Fatalf("频率：%q %q", pub.Cronspec, dec.Cronspec)
	}
	for _, p := range []jobs.Periodic{pub, dec} {
		queue, retry, unique, timeout := optsOf(p.Opts)
		if queue != "low" || retry != 0 || unique <= 0 || unique >= timeoutCeiling(p.Cronspec) || timeout != 2*time.Minute {
			t.Fatalf("%s opts: queue=%q retry=%d unique=%v timeout=%v", p.Type, queue, retry, unique, timeout)
		}
	}

	fp := &fakeSvc{publishRet: service.PublishResult{Seq: 3, Rules: 2, Changed: true}, decideRet: service.DecideResult{Blocked: 1}}
	mod := New(fp)
	if err := mod.defensePublish(context.Background(), asynq.NewTask(TypeDefensePublish, nil)); err != nil || fp.publishes != 1 {
		t.Fatalf("publish: err=%v calls=%d", err, fp.publishes)
	}
	if err := mod.defenseDecide(context.Background(), asynq.NewTask(TypeDefenseDecide, nil)); err != nil || fp.decides != 1 {
		t.Fatalf("decide: err=%v calls=%d", err, fp.decides)
	}
	sentinel := errors.New("boom")
	fp = &fakeSvc{publishErr: sentinel, decideErr: sentinel}
	if err := New(fp).defensePublish(context.Background(), asynq.NewTask(TypeDefensePublish, nil)); !errors.Is(err, sentinel) {
		t.Fatalf("publish 错误应原样包装返回：%v", err)
	}
	if err := New(fp).defenseDecide(context.Background(), asynq.NewTask(TypeDefenseDecide, nil)); !errors.Is(err, sentinel) {
		t.Fatalf("decide 错误应原样包装返回：%v", err)
	}
}

// timeoutCeiling 是定时任务去重窗口的上限：不能超过一个周期。
func timeoutCeiling(cron string) time.Duration {
	if cron == "@every 5m" {
		return 5 * time.Minute
	}
	return time.Minute
}

func (f *fakeSvc) SyncCrowdSec(_ context.Context) (bool, error) {
	f.crowdsecSyncs++
	return false, f.crowdsecErr
}

func TestDefenseAlertsScheduleAndWrapsError(t *testing.T) {
	var e *jobs.Periodic
	ps := New(&fakeSvc{}).Periodic()
	for i := range ps {
		if ps[i].Type == TypeDefenseAlerts {
			e = &ps[i]
		}
	}
	if e == nil || e.Cronspec != "@every 1m" {
		t.Fatalf("defense alerts periodic = %+v", e)
	}
	queue, retry, unique, timeout := optsOf(e.Opts)
	if queue != "low" || retry != 0 || unique != 50*time.Second || timeout != time.Minute {
		t.Fatalf("defense alerts opts: queue=%q retry=%d unique=%v timeout=%v", queue, retry, unique, timeout)
	}
	fp := &fakeSvc{alertRet: service.DefenseAlertResult{Raised: 2, Sent: 1}}
	if err := New(fp).defenseAlerts(context.Background(), asynq.NewTask(TypeDefenseAlerts, nil)); err != nil || fp.alertRuns != 1 {
		t.Fatalf("alerts: err=%v runs=%d", err, fp.alertRuns)
	}
	sentinel := errors.New("notify down")
	err := New(&fakeSvc{alertErr: sentinel}).defenseAlerts(context.Background(), asynq.NewTask(TypeDefenseAlerts, nil))
	if !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is: %v", err)
	}
	mux := asynq.NewServeMux()
	New(&fakeSvc{}).Register(mux)
	if _, pattern := mux.Handler(asynq.NewTask(TypeDefenseAlerts, nil)); pattern != TypeDefenseAlerts {
		t.Fatalf("没注册到 mux：%q", pattern)
	}
}

func TestDefenseDailyScheduleAndWrapsError(t *testing.T) {
	var e *jobs.Periodic
	ps := New(&fakeSvc{}).Periodic()
	for i := range ps {
		if ps[i].Type == TypeDefenseDaily {
			e = &ps[i]
		}
	}
	if e == nil || e.Cronspec != "@every 1h" {
		t.Fatalf("defense daily periodic = %+v", e)
	}
	queue, retry, unique, timeout := optsOf(e.Opts)
	if queue != "low" || retry != 0 || unique != 50*time.Minute || timeout != 2*time.Minute {
		t.Fatalf("defense daily opts: queue=%q retry=%d unique=%v timeout=%v", queue, retry, unique, timeout)
	}
	fp := &fakeSvc{}
	if err := New(fp).defenseDaily(context.Background(), asynq.NewTask(TypeDefenseDaily, nil)); err != nil || fp.dailyRuns != 1 {
		t.Fatalf("daily: err=%v runs=%d", err, fp.dailyRuns)
	}
	sentinel := errors.New("db down")
	if err := New(&fakeSvc{dailyErr: sentinel}).defenseDaily(context.Background(), asynq.NewTask(TypeDefenseDaily, nil)); !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is: %v", err)
	}
	mux := asynq.NewServeMux()
	New(&fakeSvc{}).Register(mux)
	if _, pattern := mux.Handler(asynq.NewTask(TypeDefenseDaily, nil)); pattern != TypeDefenseDaily {
		t.Fatalf("没注册到 mux：%q", pattern)
	}
}

func TestCrowdSecSyncScheduleAndWrapsError(t *testing.T) {
	var e *jobs.Periodic
	ps := New(&fakeSvc{}).Periodic()
	for i := range ps {
		if ps[i].Type == TypeCrowdSecSync {
			e = &ps[i]
		}
	}
	if e == nil || e.Cronspec != "@every 1m" {
		t.Fatalf("crowdsec sync periodic = %+v", e)
	}
	queue, retry, unique, timeout := optsOf(e.Opts)
	if queue != "low" || retry != 0 || unique != 50*time.Second || timeout != time.Minute {
		t.Fatalf("crowdsec sync opts: queue=%q retry=%d unique=%v timeout=%v", queue, retry, unique, timeout)
	}
	fp := &fakeSvc{}
	if err := New(fp).crowdsecSync(context.Background(), asynq.NewTask(TypeCrowdSecSync, nil)); err != nil || fp.crowdsecSyncs != 1 {
		t.Fatalf("sync: err=%v calls=%d", err, fp.crowdsecSyncs)
	}
	sentinel := errors.New("lapi down")
	err := New(&fakeSvc{crowdsecErr: sentinel}).crowdsecSync(context.Background(), asynq.NewTask(TypeCrowdSecSync, nil))
	if !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is: %v", err)
	}
}

func TestGrantExpireScheduleAndCallsService(t *testing.T) {
	var e *jobs.Periodic
	ps := New(&fakeSvc{}).Periodic()
	for i := range ps {
		if ps[i].Type == TypeGrantExpire {
			e = &ps[i]
		}
	}
	if e == nil || e.Cronspec != "@every 1m" {
		t.Fatalf("grant expire periodic = %+v", e)
	}
	queue, retry, unique, timeout := optsOf(e.Opts)
	if queue != "low" || retry != 0 || unique != 50*time.Second || timeout != 30*time.Second {
		t.Fatalf("grant expire opts: queue=%q retry=%d unique=%v timeout=%v", queue, retry, unique, timeout)
	}
	fp := &fakeSvc{}
	if err := New(fp).grantExpire(context.Background(), asynq.NewTask(TypeGrantExpire, nil)); err != nil || fp.grantExpires != 1 {
		t.Fatalf("grantExpire: err=%v calls=%d", err, fp.grantExpires)
	}
}

func TestCompactScheduleAndWrapsError(t *testing.T) {
	var e *jobs.Periodic
	ps := New(&fakeSvc{}).Periodic()
	for i := range ps {
		if ps[i].Type == TypeCompact {
			e = &ps[i]
		}
	}
	if e == nil || e.Cronspec != "14 4 * * *" {
		t.Fatalf("compact periodic = %+v", e)
	}
	queue, retry, unique, timeout := optsOf(e.Opts)
	if queue != "low" || retry != 0 || unique != 23*time.Hour || timeout != 10*time.Minute {
		t.Fatalf("compact opts: queue=%q retry=%d unique=%v timeout=%v", queue, retry, unique, timeout)
	}
	fp := &fakeSvc{}
	if err := New(fp).compact(context.Background(), asynq.NewTask(TypeCompact, nil)); err != nil || fp.compactRuns != 1 {
		t.Fatalf("compact: err=%v runs=%d", err, fp.compactRuns)
	}
	sentinel := errors.New("db down")
	if err := New(&fakeSvc{compactErr: sentinel}).compact(context.Background(), asynq.NewTask(TypeCompact, nil)); !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is: %v", err)
	}
	mux := asynq.NewServeMux()
	New(&fakeSvc{}).Register(mux)
	if _, pattern := mux.Handler(asynq.NewTask(TypeCompact, nil)); pattern != TypeCompact {
		t.Fatalf("没注册到 mux：%q", pattern)
	}
}
