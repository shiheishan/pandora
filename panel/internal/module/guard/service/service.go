// Package service 是 guard（防御中心）模块的业务层：订阅拉取与网站入口的名单、模式、拦截事件与统计。
//
// 判定在进程内做：名单读成不可变快照、原子替换，热路径（Check）只读快照与内存计数，不查库、不写库；
// 事件与小时计数由后台循环（Run）批量落库。缺省 monitor 模式只记录「本应拦」，确认没有误伤付费用户再切 enforce。
// 名单优先级：任一 allow 命中就放行；否则令牌、IP、UA 的 deny 命中即拦；再看按来源 IP 的额外限流。
package service

import (
	"context"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	"github.com/aegispanel/aegis/internal/module/guard/model"
	"github.com/aegispanel/aegis/internal/module/guard/repo"
	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/ipintel"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
	"github.com/aegispanel/aegis/internal/pkg/ratelimit"
	"github.com/aegispanel/aegis/internal/pkg/tx"
)

// auditWriter 是 audit service 的写入面。
type auditWriter interface {
	Write(ctx context.Context, e auditsvc.Event) error
}

// Limiter 是限流器的判定面；*ratelimit.Limiter 满足。nil 时不做额外限流。
type Limiter interface {
	Allow(ctx context.Context, rule ratelimit.Rule, key string) error
}

// IPClassifier 给来源地址分类（机房、云、扫描器、住宅……）；node 模块的 IP 情报满足它，guard 不另存一份地址段。
// nil 时两个「按来源网络」的开关不生效。
type IPClassifier interface {
	ClassifySource(ctx context.Context, addr netip.Addr) ipintel.Class
}

// 审计动作名。
const (
	ActionRuleAdd      = "guard.rule.add"
	ActionRuleDelete   = "guard.rule.delete"
	ActionSettingsSave = "guard.settings.save"
)

// 保留期与批量参数。
const (
	eventRetention  = 30 * 24 * time.Hour
	hourlyRetention = 400 * 24 * time.Hour
	flushEvery      = 10 * time.Second
	reloadEvery     = 30 * time.Second
	purgeEvery      = time.Hour
	purgeBatch      = 5000
	eventQueueSize  = 4096
	maxUALen        = 200
)

type counterKey struct {
	hour                   int64 // 小时起点的 Unix 秒
	scope, verdict, reason string
}

// Service 是 guard 模块对外的业务入口。
type Service struct {
	repo  *repo.Repo
	audit auditWriter
	lim   Limiter
	class IPClassifier
	owner OwnerLookup
	node  NodeSide
	paid  PaidSource

	// 探测路径缓冲（probe.go）：没匹配路由的请求按净化后的路径和客户端类别累加，flush 时落库
	pmu      sync.Mutex
	probes   map[probeKey]*probeAgg
	pdropped int

	// 账号登录与注册来源缓冲（login_source.go）
	lmu        sync.Mutex
	lsrc       map[loginKey]*loginAgg
	ldropped   int
	redis      redis.Cmdable
	alerter    Alerter
	fetches    FetchSource
	leaks      chan leakEvent
	challenger Challenger
	avail      availMemo
	behavior   BehaviorSource
	enum       *enumTracker
	dir        UserDirectory
	actions    AccountActions
	marks      MarkTracer
	tx         *tx.Manager

	snap   atomic.Pointer[snapshot]
	events chan model.Event

	mu       sync.Mutex
	counters map[counterKey]int64
	// hits 是各小时命中的请求数（告警用），只留最近两个小时
	hits map[int64]int64
	// evSeen 记着同一条事件最近一次入队的时刻（event_dedup.go），一分钟内重复的只计数、不再逐条落事件
	evSeen map[eventKey]time.Time
	// memo 是「同一令牌的不同来源 IP 数」的短期本地缓存（见 check.go）
	memoMu sync.Mutex
	memo   map[string]distinctMemo
	// now 是测试用的时钟，nil 表示 time.Now。
	now func() time.Time
}

// New 构造 guard service；lim 为 nil 时不做按来源 IP 的额外限流。
func New(r *repo.Repo, audit *auditsvc.Service, lim Limiter) *Service {
	s := &Service{repo: r, audit: audit, lim: lim, events: make(chan model.Event, eventQueueSize), counters: map[counterKey]int64{}, hits: map[int64]int64{}, evSeen: map[eventKey]time.Time{}, memo: map[string]distinctMemo{}, leaks: make(chan leakEvent, 64), enum: newEnumTracker(), probes: map[probeKey]*probeAgg{}, lsrc: map[loginKey]*loginAgg{}}
	s.snap.Store(buildSnapshot(model.Settings{Mode: ModeMonitor}, nil))
	return s
}

// UseIPClass 接上来源网络分类（app 装配时传 node service）。
func (s *Service) UseIPClass(c IPClassifier) { s.class = c }

// OwnerLookup 查来源 IP 的归属单位文本（纯真库）；只给后台画像看，不参与判定。可选端口：没放数据文件就不注入，画像里该栏为空，所以不算 MissingPorts。
type OwnerLookup interface {
	Lookup(addr netip.Addr) string
}

// UseOwner 接上归属单位查询。
func (s *Service) UseOwner(o OwnerLookup) { s.owner = o }

func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// Reload 从库里重读设置与名单并替换快照。
func (s *Service) Reload(ctx context.Context) error {
	st, err := s.repo.GetSettings(ctx)
	if err != nil {
		return err
	}
	rules, err := s.repo.AllRules(ctx)
	if err != nil {
		return err
	}
	s.snap.Store(buildSnapshot(st, rules))
	return nil
}

func (s *Service) count(scope, verdict, reason string) {
	hour := s.clock().Truncate(time.Hour).Unix()
	s.mu.Lock()
	s.counters[counterKey{hour, scope, verdict, reason}]++
	if hitVerdict(verdict) {
		s.hits[hour]++
	}
	s.mu.Unlock()
}

// flush 把内存里的事件与计数写进库；失败时计数放回去，下次再写。
func (s *Service) flush(ctx context.Context) {
	var evs []model.Event
	for len(evs) < eventQueueSize {
		select {
		case e := <-s.events:
			evs = append(evs, e)
			continue
		default:
		}
		break
	}
	if err := s.repo.InsertEvents(ctx, evs); err != nil {
		plog.From(ctx).Warn("防御事件落库失败", zap.Int("n", len(evs)), zap.Error(err))
	}
	s.mu.Lock()
	pending := s.counters
	s.counters = map[counterKey]int64{}
	s.mu.Unlock()
	if len(pending) == 0 {
		return
	}
	rows := make([]model.Hourly, 0, len(pending))
	for k, n := range pending {
		rows = append(rows, model.Hourly{Hour: time.Unix(k.hour, 0), Scope: k.scope, Verdict: k.verdict, Reason: k.reason, N: n})
	}
	if err := s.repo.AddHourly(ctx, rows); err != nil {
		plog.From(ctx).Warn("防御计数落库失败", zap.Int("rows", len(rows)), zap.Error(err))
		s.mu.Lock()
		for k, n := range pending {
			s.counters[k] += n
		}
		s.mu.Unlock()
	}
}

// Run 是后台循环：定时落库、重读快照、清保留期之外的数据；ctx 结束时再落库一次。
func (s *Service) Run(ctx context.Context) {
	if err := s.Reload(ctx); err != nil {
		plog.From(ctx).Warn("防御名单首次载入失败，先按空名单、监控模式运行", zap.Error(err))
	}
	flushT := time.NewTicker(flushEvery)
	reloadT := time.NewTicker(reloadEvery)
	purgeT := time.NewTicker(purgeEvery)
	behaviorT := time.NewTicker(behaviorEvery)
	dailyT := time.NewTicker(pullDailyEvery)
	defer behaviorT.Stop()
	defer dailyT.Stop()
	go s.runJob(ctx, "pull_daily", s.RunPullDaily)
	go func() {
		select {
		case <-time.After(30 * time.Second):
			s.runJob(ctx, "behavior", s.RunBehavior)
		case <-ctx.Done():
		}
	}()
	defer flushT.Stop()
	defer reloadT.Stop()
	defer purgeT.Stop()
	for {
		select {
		case <-ctx.Done():
			final, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			s.flush(final)
			s.flushProbes(final)
			s.flushLoginSources(final)
			cancel()
			return
		case <-flushT.C:
			s.flush(ctx)
			s.flushProbes(ctx)
			s.flushLoginSources(ctx)
			s.checkAlerts(ctx)
		case <-reloadT.C:
			if err := s.Reload(ctx); err != nil {
				plog.From(ctx).Warn("防御名单重读失败，沿用旧快照", zap.Error(err))
			}
		case <-purgeT.C:
			s.purge(ctx)
			s.purgeProbes(ctx)
			s.purgeLoginSources(ctx)
		case <-behaviorT.C:
			s.runJob(ctx, "behavior", s.RunBehavior)
		case <-dailyT.C:
			s.runJob(ctx, "pull_daily", s.RunPullDaily)
		}
	}
}

func (s *Service) purge(ctx context.Context) {
	now := s.clock()
	for {
		n, err := s.repo.PurgeEvents(ctx, now.Add(-eventRetention), purgeBatch)
		if err != nil {
			plog.From(ctx).Warn("清理防御事件失败", zap.Error(err))
			return
		}
		if n < purgeBatch {
			break
		}
	}
	if _, err := s.repo.PurgeHourly(ctx, now.Add(-hourlyRetention)); err != nil {
		plog.From(ctx).Warn("清理防御汇总失败", zap.Error(err))
	}
}

// ---------------------------------------------------------------------------
// 后台：设置、名单、事件、统计
// ---------------------------------------------------------------------------

// Settings 是防御设置。
type Settings struct {
	Mode            string
	SubIPPerMinute  int
	BlockDatacenter bool
	BlockScanner    bool
	// 风险评分的三档线；0 = 这一档不启用
	ScoreObserve, ScoreHoneypot, ScoreBlock int
	// 网站入口（登录、注册等）
	SiteIPPerMinute     int
	SiteBlockDatacenter bool
	SiteBlockScanner    bool
	// SiteChallenge：网站入口命中后不直接拦，先要求人机验证（需要人机验证已配好；没配好退回直接拦）
	SiteChallenge bool
	// SiteRequireIPv4：用户登录与登录后使用面板必须走 IPv4，IPv6 来源被拒（只管用户门户，不管后台、订阅拉取和节点通道）
	SiteRequireIPv4 bool
	// SubEnumLimit：同一来源 10 分钟内试了多少个不存在的订阅令牌就判命中（猜链接）；0 = 不启用
	SubEnumLimit int
	// SubWatermark：订阅正文里嵌入每份凭据固定的标记（Clash 系、Surge 系、sing-box），订阅被转贴时可以查回是哪个账号
	SubWatermark bool
	// 告警阈值：每小时命中数、同一令牌 24 小时内不同来源 IP 数；0 = 不告警
	AlertHitsPerHour, AlertLeakIPs int
	UpdatedAt                      time.Time
}

// GetSettings 读设置。
func (s *Service) GetSettings(ctx context.Context) (Settings, error) {
	st, err := s.repo.GetSettings(ctx)
	if err != nil {
		return Settings{}, err
	}
	return settingsFrom(st), nil
}

// SaveSettings 写设置并立即刷新快照。
func (s *Service) SaveSettings(ctx context.Context, in Settings) (Settings, error) {
	if fields := validateSettings(in); len(fields) > 0 {
		return Settings{}, errs.Invalid(fields)
	}
	before, err := s.repo.GetSettings(ctx)
	if err != nil {
		return Settings{}, err
	}
	return s.saveValidated(ctx, in, before)
}

// validateSettings 校验一份设置，返回字段名到提示；空 = 合法。保存和配置模拟共用。
func validateSettings(in Settings) map[string]string {
	fields := map[string]string{}
	if in.Mode != ModeMonitor && in.Mode != ModeEnforce {
		fields["mode"] = "只能是监控或拦截"
	}
	if in.SubIPPerMinute < 0 || in.SubIPPerMinute > 100000 {
		fields["sub_ip_per_minute"] = "填 0 到 100000，0 表示不额外限制"
	}
	if in.SiteIPPerMinute < 0 || in.SiteIPPerMinute > 100000 {
		fields["site_ip_per_minute"] = "填 0 到 100000，0 表示不额外限制"
	}
	if in.SubEnumLimit < 0 || in.SubEnumLimit > 200 {
		fields["sub_enum_limit"] = "填 0 到 200，0 表示不启用"
	}
	if in.AlertHitsPerHour < 0 || in.AlertHitsPerHour > 10_000_000 {
		fields["alert_hits_per_hour"] = "填 0 到 10000000，0 表示不告警"
	}
	if in.AlertLeakIPs < 0 || in.AlertLeakIPs > 1000 {
		fields["alert_leak_ips"] = "填 0 到 1000，0 表示不告警"
	}
	for name, v := range map[string]int{"score_observe": in.ScoreObserve, "score_honeypot": in.ScoreHoneypot, "score_block": in.ScoreBlock} {
		if v < 0 || v > 1000 {
			fields[name] = "填 0 到 1000，0 表示不启用这一档"
		}
	}
	if len(fields) == 0 {
		if msg := scoreOrderProblem(in.ScoreObserve, in.ScoreHoneypot, in.ScoreBlock); msg != "" {
			fields["score_honeypot"] = msg
		}
	}
	return fields
}

func (s *Service) saveValidated(ctx context.Context, in Settings, before model.Settings) (Settings, error) {
	next := model.Settings{
		Mode: in.Mode, SubIPPerMinute: in.SubIPPerMinute, BlockDatacenter: in.BlockDatacenter, BlockScanner: in.BlockScanner,
		ScoreObserve: in.ScoreObserve, ScoreHoneypot: in.ScoreHoneypot, ScoreBlock: in.ScoreBlock,
		SiteIPPerMinute: in.SiteIPPerMinute, SiteBlockDatacenter: in.SiteBlockDatacenter, SiteBlockScanner: in.SiteBlockScanner, SiteChallenge: in.SiteChallenge, SiteRequireIPv4: in.SiteRequireIPv4, SubEnumLimit: in.SubEnumLimit, SubWatermark: in.SubWatermark,
		AlertHitsPerHour: in.AlertHitsPerHour, AlertLeakIPs: in.AlertLeakIPs,
	}
	if p, ok := authn.From(ctx); ok {
		id := p.UserID
		next.UpdatedBy = &id
	}
	if err := s.repo.SaveSettings(ctx, next); err != nil {
		return Settings{}, err
	}
	if err := s.audit.Write(ctx, auditsvc.Event{Action: ActionSettingsSave, ResourceType: "guard_settings", Data: map[string]any{
		"before": settingsAudit(before),
		"after":  settingsAudit(next),
	}}); err != nil {
		return Settings{}, err
	}
	if err := s.Reload(ctx); err != nil {
		return Settings{}, err
	}
	return s.GetSettings(ctx)
}

func settingsFrom(st model.Settings) Settings {
	return Settings{
		Mode: st.Mode, SubIPPerMinute: st.SubIPPerMinute, BlockDatacenter: st.BlockDatacenter, BlockScanner: st.BlockScanner,
		ScoreObserve: st.ScoreObserve, ScoreHoneypot: st.ScoreHoneypot, ScoreBlock: st.ScoreBlock,
		SiteIPPerMinute: st.SiteIPPerMinute, SiteBlockDatacenter: st.SiteBlockDatacenter, SiteBlockScanner: st.SiteBlockScanner, SiteChallenge: st.SiteChallenge, SiteRequireIPv4: st.SiteRequireIPv4, SubEnumLimit: st.SubEnumLimit, SubWatermark: st.SubWatermark,
		AlertHitsPerHour: st.AlertHitsPerHour, AlertLeakIPs: st.AlertLeakIPs,
		UpdatedAt: st.UpdatedAt,
	}
}

func settingsAudit(st model.Settings) map[string]any {
	return map[string]any{
		"mode": st.Mode, "sub_ip_per_minute": st.SubIPPerMinute, "block_datacenter": st.BlockDatacenter, "block_scanner": st.BlockScanner,
		"score_observe": st.ScoreObserve, "score_honeypot": st.ScoreHoneypot, "score_block": st.ScoreBlock,
		"site_ip_per_minute": st.SiteIPPerMinute, "site_block_datacenter": st.SiteBlockDatacenter, "site_block_scanner": st.SiteBlockScanner, "site_challenge": st.SiteChallenge, "site_require_ipv4": st.SiteRequireIPv4, "sub_enum_limit": st.SubEnumLimit, "sub_watermark": st.SubWatermark,
		"alert_hits_per_hour": st.AlertHitsPerHour, "alert_leak_ips": st.AlertLeakIPs,
	}
}

// scoreOrderProblem 要求启用的几档线从低到高：观察 <= 蜜罐 <= 拦截，否则低的那档永远轮不到。
func scoreOrderProblem(observe, honeypot, block int) string {
	if observe > 0 && honeypot > 0 && observe > honeypot {
		return "观察线不能高于蜜罐线"
	}
	if honeypot > 0 && block > 0 && honeypot > block {
		return "蜜罐线不能高于拦截线"
	}
	if observe > 0 && block > 0 && observe > block {
		return "观察线不能高于拦截线"
	}
	return ""
}

// Rule 是名单的一条。
type Rule struct {
	ID        uuid.UUID
	Kind      string
	Action    string
	Scope     string
	Value     string
	Note      string
	CreatedAt time.Time
}

func ruleFrom(r model.Rule) Rule {
	return Rule{ID: r.ID, Kind: r.Kind, Action: r.Action, Scope: r.Scope, Value: r.Value, Note: r.Note, CreatedAt: r.CreatedAt}
}

// RuleFilter 是名单列表的筛选。
type RuleFilter struct {
	Kind, Action, Scope, Q string
	Limit, Offset          int
}

// ListRules 分页列名单。
func (s *Service) ListRules(ctx context.Context, f RuleFilter) ([]Rule, int64, error) {
	rows, total, err := s.repo.ListRules(ctx, repo.RuleFilter{Kind: f.Kind, Action: f.Action, Scope: f.Scope, Q: strings.TrimSpace(f.Q), Limit: f.Limit, Offset: f.Offset})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Rule, 0, len(rows))
	for _, r := range rows {
		out = append(out, ruleFrom(r))
	}
	return out, total, nil
}

// AddRulesInput 是批量加名单：同一类型、动作、范围，多行值。
type AddRulesInput struct {
	Kind, Action, Scope, Note string
	Values                    []string
}

// AddRulesResult 是加名单的结果：新增几条、已存在跳过几条、写错了的值（原样回给界面）。
type AddRulesResult struct {
	Added, Existing int
	Invalid         []string
}

const maxRulesPerRequest = 1000

// AddRules 批量加名单并刷新快照。
func (s *Service) AddRules(ctx context.Context, in AddRulesInput) (AddRulesResult, error) {
	fields := map[string]string{}
	if in.Kind != KindIP && in.Kind != KindUA && in.Kind != KindToken {
		fields["kind"] = "类型不对"
	}
	if in.Action != ActionDeny && in.Action != ActionAllow {
		fields["action"] = "动作不对"
	}
	if in.Scope != ScopeSubscription && in.Scope != ScopeSite && in.Scope != ScopeAll {
		fields["scope"] = "范围不对"
	}
	if len([]rune(in.Note)) > 200 {
		fields["note"] = "备注最多 200 个字"
	}
	if len(in.Values) == 0 || len(in.Values) > maxRulesPerRequest {
		fields["values"] = "一次填 1 到 1000 条"
	}
	if len(fields) > 0 {
		return AddRulesResult{}, errs.Invalid(fields)
	}
	var creator *uuid.UUID
	if p, ok := authn.From(ctx); ok {
		id := p.UserID
		creator = &id
	}
	seen := map[string]bool{}
	rows := make([]model.Rule, 0, len(in.Values))
	var res AddRulesResult
	for _, raw := range in.Values {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		v, ok := NormalizeRuleValue(in.Kind, raw)
		if !ok {
			res.Invalid = append(res.Invalid, strings.TrimSpace(raw))
			continue
		}
		if seen[v] {
			continue
		}
		seen[v] = true
		rows = append(rows, model.Rule{Kind: in.Kind, Action: in.Action, Scope: in.Scope, Value: v, Note: strings.TrimSpace(in.Note), CreatedBy: creator})
	}
	if len(res.Invalid) > 0 && len(rows) == 0 {
		return res, errs.Invalid(map[string]string{"values": "没有一条能识别：IP 写单个地址或网段，UA 至少 2 个字符，令牌写原文或 64 位哈希"})
	}
	added, err := s.repo.InsertRules(ctx, rows)
	if err != nil {
		return AddRulesResult{}, err
	}
	res.Added = int(added)
	res.Existing = len(rows) - res.Added
	if err := s.audit.Write(ctx, auditsvc.Event{Action: ActionRuleAdd, ResourceType: "guard_rule", Data: map[string]any{
		"kind": in.Kind, "action": in.Action, "scope": in.Scope, "added": res.Added, "existing": res.Existing, "invalid": len(res.Invalid),
	}}); err != nil {
		return AddRulesResult{}, err
	}
	if err := s.Reload(ctx); err != nil {
		return AddRulesResult{}, err
	}
	return res, nil
}

// DeleteRule 删一条名单并刷新快照。
func (s *Service) DeleteRule(ctx context.Context, id uuid.UUID) error {
	row, ok, err := s.repo.DeleteRule(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return errs.New(errs.NotFound)
	}
	if err := s.audit.Write(ctx, auditsvc.Event{Action: ActionRuleDelete, ResourceType: "guard_rule", ResourceID: &row.ID, Data: map[string]any{
		"kind": row.Kind, "action": row.Action, "scope": row.Scope,
	}}); err != nil {
		return err
	}
	return s.Reload(ctx)
}

// Event 是一条被拦或本应被拦的请求。
type Event struct {
	ID        uuid.UUID
	At        time.Time
	Scope     string
	Verdict   string
	Reason    string
	IP        string
	UserAgent string
	TokenHash string
	Detail    string
}

// EventFilter 是事件列表的筛选。
type EventFilter struct {
	Scope, Verdict, IP string
	Limit, Offset      int
}

// ListEvents 分页列事件。
func (s *Service) ListEvents(ctx context.Context, f EventFilter) ([]Event, int64, error) {
	rows, total, err := s.repo.ListEvents(ctx, repo.EventFilter{Scope: f.Scope, Verdict: f.Verdict, IP: f.IP, Limit: f.Limit, Offset: f.Offset})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Event, 0, len(rows))
	for _, e := range rows {
		out = append(out, Event{ID: e.ID, At: e.At, Scope: e.Scope, Verdict: e.Verdict, Reason: e.Reason, IP: e.IP, UserAgent: e.UserAgent, TokenHash: e.TokenHash, Detail: e.Detail})
	}
	return out, total, nil
}

// Totals 是一个范围在统计窗口里的合计。
type Totals struct {
	Pass, WouldBlock, Blocked, Observe, WouldHoneypot, Honeypot, Challenged int64
}

// TrendPoint 是一个小时的合计。
type TrendPoint struct {
	Hour                                                                    time.Time
	Pass, WouldBlock, Blocked, Observe, WouldHoneypot, Honeypot, Challenged int64
}

// ScopeStats 是一个范围的统计。
type ScopeStats struct {
	Totals  Totals
	Trend   []TrendPoint
	Reasons map[string]int64 // 拦截与本应拦截的原因分布
}

// Overview 是防御总览：模式、各范围的统计。
type Overview struct {
	Mode  string
	Hours int
	Scope map[string]ScopeStats
}

// Overview 读最近 hours 小时的统计（含当前尚未落库的内存计数）。
func (s *Service) Overview(ctx context.Context, hours int) (Overview, error) {
	if hours < 1 || hours > 24*30 {
		return Overview{}, errs.Invalid(map[string]string{"hours": "填 1 到 720"})
	}
	st, err := s.repo.GetSettings(ctx)
	if err != nil {
		return Overview{}, err
	}
	since := s.clock().Truncate(time.Hour).Add(-time.Duration(hours-1) * time.Hour)
	rows, err := s.repo.HourlySince(ctx, since)
	if err != nil {
		return Overview{}, err
	}
	// 还没落库的内存计数也算进去，刚发生的拦截马上能在看板上看到
	s.mu.Lock()
	for k, n := range s.counters {
		if t := time.Unix(k.hour, 0); !t.Before(since) {
			rows = append(rows, model.Hourly{Hour: t, Scope: k.scope, Verdict: k.verdict, Reason: k.reason, N: n})
		}
	}
	s.mu.Unlock()
	out := Overview{Mode: st.Mode, Hours: hours, Scope: map[string]ScopeStats{}}
	byHour := map[string]map[int64]*TrendPoint{}
	for _, sc := range []string{ScopeSubscription, ScopeSite} {
		out.Scope[sc] = ScopeStats{Reasons: map[string]int64{}}
		byHour[sc] = map[int64]*TrendPoint{}
	}
	for _, r := range rows {
		ss, ok := out.Scope[r.Scope]
		if !ok {
			continue
		}
		pt := byHour[r.Scope][r.Hour.Unix()]
		if pt == nil {
			pt = &TrendPoint{Hour: r.Hour}
			byHour[r.Scope][r.Hour.Unix()] = pt
		}
		switch r.Verdict {
		case VerdictPass:
			ss.Totals.Pass += r.N
			pt.Pass += r.N
		case VerdictWouldBlock:
			ss.Totals.WouldBlock += r.N
			pt.WouldBlock += r.N
			ss.Reasons[r.Reason] += r.N
		case VerdictBlocked:
			ss.Totals.Blocked += r.N
			pt.Blocked += r.N
			ss.Reasons[r.Reason] += r.N
		case VerdictObserve:
			ss.Totals.Observe += r.N
			pt.Observe += r.N
			ss.Reasons[r.Reason] += r.N
		case VerdictWouldHoneypot:
			ss.Totals.WouldHoneypot += r.N
			pt.WouldHoneypot += r.N
			ss.Reasons[r.Reason] += r.N
		case VerdictHoneypot:
			ss.Totals.Honeypot += r.N
			pt.Honeypot += r.N
			ss.Reasons[r.Reason] += r.N
		case VerdictChallenged:
			ss.Totals.Challenged += r.N
			pt.Challenged += r.N
			ss.Reasons[r.Reason] += r.N
		}
		out.Scope[r.Scope] = ss
	}
	for sc, ss := range out.Scope {
		// 趋势按整点补零，图上没有断档
		for i := 0; i < hours; i++ {
			h := since.Add(time.Duration(i) * time.Hour)
			if pt := byHour[sc][h.Unix()]; pt != nil {
				ss.Trend = append(ss.Trend, *pt)
			} else {
				ss.Trend = append(ss.Trend, TrendPoint{Hour: h})
			}
		}
		out.Scope[sc] = ss
	}
	return out, nil
}

// MissingPorts 返回还没注入的必需端口名（见 panel-architecture.md）：来源网络分类漏接，两个按来源网络的开关会悄悄不生效。
func (s *Service) MissingPorts() []string {
	var missing []string
	if s.class == nil {
		missing = append(missing, "IPClassifier")
	}
	if s.alerter == nil {
		missing = append(missing, "Alerter")
	}
	if s.fetches == nil {
		missing = append(missing, "FetchSource")
	}
	if s.challenger == nil {
		missing = append(missing, "Challenger")
	}
	if s.behavior == nil {
		missing = append(missing, "BehaviorSource")
	}
	if s.dir == nil {
		missing = append(missing, "UserDirectory")
	}
	if s.actions == nil {
		missing = append(missing, "AccountActions")
	}
	return missing
}
