// Package task 是 node 模块的 asynq 任务：节点数据的保留期清理、strict 设备模式的重新判定、节点流量按重置日清零、过期 ECH 密钥清理、在线升级超时巡检、IP 情报（ASN 表）刷新。
package task

import (
	"context"
	"fmt"
	"time"

	"github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/pkg/jobs"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
	"github.com/hibiken/asynq"
	"go.uber.org/zap"
)

// TypeRetention 是节点数据保留期清理任务类型。
const TypeRetention = "retention:node"

// TypeDevicesStrict 是 strict 设备模式的重新判定任务类型。
const TypeDevicesStrict = "devices:strict"

// TypeGrantExpire 是独立节点授权到期巡检任务类型：把到期的有效授权翻成 expired 并推进名单纪元（每分钟）。
const TypeGrantExpire = "node:grant_expire"

// TypeTrafficReset 是节点流量按重置日清零的任务类型。
const TypeTrafficReset = "node:traffic_reset"

// TypeECHPurge 是过期 ECH 密钥清理任务类型。
const TypeECHPurge = "node:ech_purge"

// TypeUpgradeWatch 是在线升级超时巡检任务类型（过了期限仍未结束的任务标为 timed_out）。
const TypeUpgradeWatch = "node:upgrade_watch"

// TypeIPIntelRefresh 是 IP 情报（ASN 表）刷新任务类型：条件请求数据源，源没变就几乎没开销。
const TypeIPIntelRefresh = "node:ipintel_refresh"

// TypeIPListsRefresh 是前缀名单刷新任务类型：Tor 出口名单变化快（每天），云厂商地址段每周几次。
const TypeIPListsRefresh = "node:iplists_refresh"

// TypeDefensePublish 是防御规则包的编译与签发任务类型：到期规则清扫、内容有变或满 6 小时就重新签发，没变几乎没开销。
const TypeDefensePublish = "node:defense_publish"

// TypeDefenseDecide 是防御决策引擎任务类型：对近期活跃的可疑来源做画像并自动建 L4 规则、提议 L5。
const TypeDefenseDecide = "node:defense_decide"

// TypeCrowdSecSync 是 CrowdSec 决定流同步任务类型（灰名单，DEF-602）：没配置 CrowdSec 时什么都不做。
const TypeCrowdSecSync = "node:crowdsec_sync"

// TypeDefenseAlerts 是节点防御告警评估任务类型（DEF-702）：规则包被拒收、断路器触发、防御层熄火、事件激增时通知管理员群组。
const TypeDefenseAlerts = "node:defense_alerts"

// TypeDefenseDaily 是防御按天汇总任务类型：从小时汇总重算昨天与今天的按天汇总（永久保留的长期数据）。
const TypeDefenseDaily = "node:defense_daily"

// TypeCompact 是节点历史数据分级压缩任务类型：指标降采样、流量留档清原文、节点 × 订阅小时汇总按日合并（保留期不变，越旧留得越稀）。
const TypeCompact = "node:compact"

const (
	purgeBatch = 5000
	maxBatches = 200
)

// Service 是任务用到的 node service 方法。
type Service interface {
	PurgeRetention(ctx context.Context, table string, now time.Time, batch int) (int64, error)
	// RecheckStrictDevices：strict 模式下重算超限订阅集合，变了推进名单纪元；loose 时什么都不做。
	RecheckStrictDevices(ctx context.Context) error
	// ExpireGrants：把到期的独立节点授权翻成 expired，翻了就推进名单纪元；返回翻了几条。
	ExpireGrants(ctx context.Context) (int64, error)
	// ResetDueNodeTraffic：对设了重置日的节点按周期起点清零用量。
	ResetDueNodeTraffic(ctx context.Context) (int, error)
	// PurgeRetiredECHKeys：删除过渡期已过的旧 ECH 密钥。
	PurgeRetiredECHKeys(ctx context.Context) (int64, error)
	// WatchUpgrades：把过了期限仍未结束的在线升级任务标为 timed_out，返回改了几条。
	WatchUpgrades(ctx context.Context) (int, error)
	// RefreshIPIntel：拉一次 ASN 数据源并在合格时替换生效版；返回是否换了数据。守卫拒绝、网络错误都返回错误，旧数据不动。
	RefreshIPIntel(ctx context.Context) (bool, error)
	// RefreshIPLists：逐个拉前缀名单（Tor 出口、云厂商地址段），各自合格才替换；返回换了数据的个数，有名单失败时返回合并后的错误。
	RefreshIPLists(ctx context.Context) (int, error)
	// PublishDefenseRules：编译并（需要时）签发规则包。签名密钥不可用、读豁免失败都返回错误，旧包不动。
	PublishDefenseRules(ctx context.Context) (service.PublishResult, error)
	// DecideDefense：跑一轮决策引擎。
	DecideDefense(ctx context.Context) (service.DecideResult, error)
	// SyncCrowdSec：拉一次 CrowdSec 决定流；返回集合是否有变化。失败时已有集合保持不动。
	SyncCrowdSec(ctx context.Context) (bool, error)
	// EvaluateDefenseAlerts：评估节点防御告警并经 notify 排给管理员群组；同一次事件只发一次。
	EvaluateDefenseAlerts(ctx context.Context) (service.DefenseAlertResult, error)
	// RollupDefenseDaily：从小时汇总重算昨天与今天的防御按天汇总，返回写了几行。
	RollupDefenseDaily(ctx context.Context) (int64, error)
	// CompactHistory：跑一轮历史数据分级压缩，返回各步处理的行数；可重复执行。
	CompactHistory(ctx context.Context) (service.CompactResult, error)
}

// Module 注册 node 相关的 asynq 任务与定时调度。
type Module struct {
	svc Service
	now func() time.Time
}

// New 构造 node 任务模块；时钟默认为 time.Now。
func New(svc Service) *Module {
	return &Module{svc: svc, now: time.Now}
}

// Register 把任务处理函数挂到 mux。
func (m *Module) Register(mux *asynq.ServeMux) {
	mux.HandleFunc(TypeRetention, m.retention)
	mux.HandleFunc(TypeDevicesStrict, m.devicesStrict)
	mux.HandleFunc(TypeTrafficReset, m.trafficReset)
	mux.HandleFunc(TypeGrantExpire, m.grantExpire)
	mux.HandleFunc(TypeECHPurge, m.echPurge)
	mux.HandleFunc(TypeUpgradeWatch, m.upgradeWatch)
	mux.HandleFunc(TypeIPIntelRefresh, m.ipIntelRefresh)
	mux.HandleFunc(TypeIPListsRefresh, m.ipListsRefresh)
	mux.HandleFunc(TypeDefensePublish, m.defensePublish)
	mux.HandleFunc(TypeDefenseDecide, m.defenseDecide)
	mux.HandleFunc(TypeCrowdSecSync, m.crowdsecSync)
	mux.HandleFunc(TypeDefenseAlerts, m.defenseAlerts)
	mux.HandleFunc(TypeDefenseDaily, m.defenseDaily)
	mux.HandleFunc(TypeCompact, m.compact)
}

// compact 跑一轮历史数据分级压缩；做到哪算哪（已做的不回退），出错包装返回（MaxRetry 0，明天接着做）。
func (m *Module) compact(ctx context.Context, _ *asynq.Task) error {
	res, err := m.svc.CompactHistory(ctx)
	plog.From(ctx).Info("node compact done", zap.Int64("metrics_thinned", res.MetricsThinned),
		zap.Int64("reports_trimmed", res.ReportsTrimmed), zap.Int64("hourly_merged", res.HourlyMerged))
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		return fmt.Errorf("节点历史数据压缩: %w", err)
	}
	return nil
}

// defenseDaily 重算防御按天汇总；出错包装返回（MaxRetry 0，下一小时再来，任何一次都能补齐这两天）。
func (m *Module) defenseDaily(ctx context.Context, _ *asynq.Task) error {
	if _, err := m.svc.RollupDefenseDaily(ctx); err != nil {
		return fmt.Errorf("防御按天汇总: %w", err)
	}
	return nil
}

// defenseAlerts 评估一轮防御告警；有告警成立时记一条信息日志，出错包装返回（MaxRetry 0，下一分钟再来）。
func (m *Module) defenseAlerts(ctx context.Context, _ *asynq.Task) error {
	res, err := m.svc.EvaluateDefenseAlerts(ctx)
	if res.Raised > 0 {
		plog.From(ctx).Info("defense alerts", zap.Int("raised", res.Raised), zap.Int("sent", res.Sent))
	}
	if err != nil {
		return fmt.Errorf("节点防御告警评估: %w", err)
	}
	return nil
}

// crowdsecSync 同步 CrowdSec 决定流；出错包装返回（MaxRetry 0，下一分钟再来），错误里不含密钥。
func (m *Module) crowdsecSync(ctx context.Context, _ *asynq.Task) error {
	if _, err := m.svc.SyncCrowdSec(ctx); err != nil {
		return fmt.Errorf("CrowdSec 决定流同步: %w", err)
	}
	return nil
}

// Periodic 声明节点数据保留期清理（每天凌晨）、strict 设备判定（每分钟）、节点流量重置（每 5 分钟）、过期 ECH 密钥清理（每小时）与在线升级超时巡检（每分钟）。
func (m *Module) Periodic() []jobs.Periodic {
	return []jobs.Periodic{
		{
			Cronspec: "44 3 * * *",
			Type:     TypeRetention,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(10 * time.Minute),
				asynq.Unique(23 * time.Hour),
			},
		},
		{
			Cronspec: "@every 1m",
			Type:     TypeDevicesStrict,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(30 * time.Second),
				asynq.Unique(50 * time.Second),
			},
		},
		{
			Cronspec: "@every 5m",
			Type:     TypeTrafficReset,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(1 * time.Minute),
				asynq.Unique(4 * time.Minute),
			},
		},
		{
			Cronspec: "@every 1h",
			Type:     TypeECHPurge,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(1 * time.Minute),
				asynq.Unique(50 * time.Minute),
			},
		},
		{
			Cronspec: "@every 1m",
			Type:     TypeUpgradeWatch,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(30 * time.Second),
				asynq.Unique(50 * time.Second),
			},
		},
		{
			Cronspec: "@every 1h",
			Type:     TypeIPIntelRefresh,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(5 * time.Minute),
				asynq.Unique(50 * time.Minute),
			},
		},
		{
			Cronspec: "@every 6h",
			Type:     TypeIPListsRefresh,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(5 * time.Minute),
				asynq.Unique(5 * time.Hour),
			},
		},
		{
			Cronspec: "@every 1m",
			Type:     TypeDefensePublish,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(2 * time.Minute),
				asynq.Unique(50 * time.Second),
			},
		},
		{
			Cronspec: "@every 5m",
			Type:     TypeDefenseDecide,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(2 * time.Minute),
				asynq.Unique(4 * time.Minute),
			},
		},
		{
			Cronspec: "@every 1m",
			Type:     TypeCrowdSecSync,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(1 * time.Minute),
				asynq.Unique(50 * time.Second),
			},
		},
		{
			Cronspec: "@every 1m",
			Type:     TypeDefenseAlerts,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(1 * time.Minute),
				asynq.Unique(50 * time.Second),
			},
		},
		{
			Cronspec: "@every 1h",
			Type:     TypeDefenseDaily,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(2 * time.Minute),
				asynq.Unique(50 * time.Minute),
			},
		},
		{
			Cronspec: "@every 1m",
			Type:     TypeGrantExpire,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(30 * time.Second),
				asynq.Unique(50 * time.Second),
			},
		},
		{
			// 排在保留期清理（03:44）之后：先删过期的，再压剩下的
			Cronspec: "14 4 * * *",
			Type:     TypeCompact,
			Opts: []asynq.Option{
				asynq.Queue("low"),
				asynq.MaxRetry(0),
				asynq.Timeout(10 * time.Minute),
				asynq.Unique(23 * time.Hour),
			},
		},
	}
}

// grantExpire 把到期的独立节点授权翻成 expired；出错原样包装返回（下一分钟再来）。
func (m *Module) grantExpire(ctx context.Context, _ *asynq.Task) error {
	if _, err := m.svc.ExpireGrants(ctx); err != nil {
		return fmt.Errorf("独立节点授权到期巡检: %w", err)
	}
	return nil
}

func (m *Module) retention(ctx context.Context, _ *asynq.Task) error {
	now := m.now()
	perTable := make(map[string]int64, len(service.RetentionTables))
	var total int64

	for _, table := range service.RetentionTables {
		tableDeleted, err := jobs.PurgeInBatches(ctx, purgeBatch, maxBatches, func(ctx context.Context, limit int) (int64, error) {
			return m.svc.PurgeRetention(ctx, table, now, limit)
		})
		if err != nil {
			if ctx.Err() != nil {
				return err
			}
			return fmt.Errorf("节点数据保留期清理 %s: %w", table, err)
		}
		perTable[table] = tableDeleted
		total += tableDeleted
	}

	fields := make([]zap.Field, 0, len(service.RetentionTables)+1)
	fields = append(fields, zap.Int64("total", total))
	for _, table := range service.RetentionTables {
		fields = append(fields, zap.Int64(table, perTable[table]))
	}
	plog.From(ctx).Info("node retention done", fields...)
	return nil
}

// devicesStrict 调 service 重新判定；出错原样返回（MaxRetry 0，下一分钟再算）。
func (m *Module) devicesStrict(ctx context.Context, _ *asynq.Task) error {
	if err := m.svc.RecheckStrictDevices(ctx); err != nil {
		return fmt.Errorf("strict 设备判定: %w", err)
	}
	return nil
}

// trafficReset 调 service 对到期节点流量清零；出错原样包装返回。
func (m *Module) trafficReset(ctx context.Context, _ *asynq.Task) error {
	if _, err := m.svc.ResetDueNodeTraffic(ctx); err != nil {
		return fmt.Errorf("节点流量按重置日清零: %w", err)
	}
	return nil
}

// echPurge 调 service 清理过期 ECH 密钥。
func (m *Module) echPurge(ctx context.Context, _ *asynq.Task) error {
	if _, err := m.svc.PurgeRetiredECHKeys(ctx); err != nil {
		return fmt.Errorf("清理过期 ECH 密钥: %w", err)
	}
	return nil
}

// upgradeWatch 调 service 做在线升级超时巡检；出错包装返回（MaxRetry 0，下一分钟再巡）。
func (m *Module) upgradeWatch(ctx context.Context, _ *asynq.Task) error {
	n, err := m.svc.WatchUpgrades(ctx)
	if err != nil {
		return fmt.Errorf("在线升级超时巡检: %w", err)
	}
	if n > 0 {
		plog.From(ctx).Info("node upgrade watch timed out jobs", zap.Int("timed_out", n))
	}
	return nil
}

// ipIntelRefresh 刷新 ASN 数据；失败包装返回（MaxRetry 0，下个整点再来），状态与告警日志由 service 记。
func (m *Module) ipIntelRefresh(ctx context.Context, _ *asynq.Task) error {
	if _, err := m.svc.RefreshIPIntel(ctx); err != nil {
		return fmt.Errorf("IP 情报数据刷新: %w", err)
	}
	return nil
}

// ipListsRefresh 刷新前缀名单；任一名单失败都包装返回（MaxRetry 0，下个周期再来），状态与告警日志由 service 记。
func (m *Module) ipListsRefresh(ctx context.Context, _ *asynq.Task) error {
	if _, err := m.svc.RefreshIPLists(ctx); err != nil {
		return fmt.Errorf("前缀名单刷新: %w", err)
	}
	return nil
}

// defensePublish 编译并签发规则包；签发了新包才记一条信息日志，出错包装返回（MaxRetry 0，下一分钟再来）。
func (m *Module) defensePublish(ctx context.Context, _ *asynq.Task) error {
	res, err := m.svc.PublishDefenseRules(ctx)
	if err != nil {
		return fmt.Errorf("防御规则包签发: %w", err)
	}
	if res.Changed {
		plog.From(ctx).Info("defense rules published", zap.Int64("seq", res.Seq), zap.Int("rules", res.Rules))
	}
	return nil
}

// defenseDecide 跑一轮决策引擎；出错包装返回，有新建或提议时记一条信息日志。
func (m *Module) defenseDecide(ctx context.Context, _ *asynq.Task) error {
	res, err := m.svc.DecideDefense(ctx)
	if err != nil {
		return fmt.Errorf("防御决策: %w", err)
	}
	if res.Blocked > 0 || res.Proposed > 0 {
		plog.From(ctx).Info("defense decisions", zap.Int("blocked", res.Blocked), zap.Int("proposed", res.Proposed), zap.Int("exempt", res.Exempt), zap.Int("capped", res.Capped))
	}
	return nil
}

var _ jobs.Module = (*Module)(nil)
