package service

// 外部情报灰名单（defense_greylist.go）的 PostgreSQL 集成测试：策略开关、编译进规则包的内容与上限、豁免、名单拉取与缩水守卫、
// CrowdSec 同步，以及「灰名单永远不产生 L4 以上规则」。数据源用本地 httptest 服务，不碰外网。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aegispanel/aegis/internal/pkg/crowdsec"
	"github.com/aegispanel/aegis/internal/pkg/ipintel"
	"github.com/aegispanel/nodeapi/defrules"
)

// greyEnv 在规则环境上接一个灰名单数据源（纯文本名单）与一个 CrowdSec 假 LAPI。
type greyEnv struct {
	svc  *Service
	ctx  context.Context
	list *intelSource
	lapi *httptest.Server

	lapiBody    atomic.Value // string
	lapiStatus  atomic.Int32
	lapiStartup atomic.Value // []bool 记录每次请求的 startup 参数
	lapiKey     atomic.Value
	lapiCalls   atomic.Int32
}

func listText(n int, base string) []byte {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "%s.%d.0/24\n", base, i*2) // 隔一个放一个，互不相邻
	}
	return []byte(b.String())
}

func newGreyEnv(t *testing.T) *greyEnv {
	t.Helper()
	svc, _, ctx, _ := newRulesEnv(t)
	e := &greyEnv{svc: svc, ctx: ctx, list: newIntelSource(t, listText(30, "198.51"))}
	e.lapiBody.Store(`{"new":null,"deleted":null}`)
	e.lapiStartup.Store([]bool(nil))
	e.lapi = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.lapiCalls.Add(1)
		e.lapiKey.Store(r.Header.Get("X-Api-Key"))
		prev, _ := e.lapiStartup.Load().([]bool)
		e.lapiStartup.Store(append(append([]bool(nil), prev...), r.URL.Query().Get("startup") == "true"))
		if c := int(e.lapiStatus.Load()); c != 0 {
			w.WriteHeader(c)
			return
		}
		fmt.Fprint(w, e.lapiBody.Load().(string))
	}))
	t.Cleanup(e.lapi.Close)
	// 名单：不碰默认的 Tor / 云名单；灰名单名单直接装进 extra（UseGreylist 要求 https，测试服务是 http）
	svc.UseIPListSources([]ipListSource{}, e.list.srv.Client(), ipintel.DefaultListLimits)
	if err := svc.UseGreylist(GreylistConfig{CrowdSecURL: e.lapi.URL, CrowdSecKey: "bouncer-key-xyz"}, e.lapi.Client()); err != nil {
		t.Fatal(err)
	}
	svc.lists.extra = []ipListSource{{
		Name: "grey_scanners", Short: "scanners", URL: e.list.srv.URL, Parse: ipintel.ParsePrefixList,
		MinRows: greyListMinRows, MaxShrink: greyListMaxShrink, Grey: defrules.LevelTarpit,
	}}
	return e
}

func (e *greyEnv) setPolicy(t *testing.T, mode string) {
	t.Helper()
	if _, err := e.svc.UpdateDefensePolicyGreylist(e.ctx, mode, "测试切到 "+mode); err != nil {
		t.Fatal(err)
	}
}

func (e *greyEnv) bundle(t *testing.T) defrules.Bundle {
	t.Helper()
	if _, err := e.svc.PublishDefenseRules(e.ctx); err != nil {
		t.Fatal(err)
	}
	b, _ := currentBundle(t, e.svc, e.ctx)
	return b
}

func greyRules(b defrules.Bundle) []defrules.Rule {
	var out []defrules.Rule
	for _, r := range b.Rules {
		if r.Op == defrules.Grey {
			out = append(out, r)
		}
	}
	return out
}

func (e *greyEnv) lapiNew(decisions ...string) {
	e.lapiBody.Store(`{"new":[` + strings.Join(decisions, ",") + `],"deleted":null}`)
}

func lapiDec(scope, value, typ, scenario, dur string) string {
	return fmt.Sprintf(`{"origin":"CAPI","scenario":%q,"scope":%q,"type":%q,"value":%q,"duration":%q}`, scenario, scope, typ, value, dur)
}

// 缺省 off：名单与决定都有数据，规则包里也没有任何灰名单规则（旧节点不会收到不认识的操作）。
func TestGreylistPolicyDefaultsOffAndEmitsNothingPG(t *testing.T) {
	e := newGreyEnv(t)
	if p, err := e.svc.DefensePolicy(e.ctx, PolicyGreylist); err != nil || p.Mode != DefenseModeOff {
		t.Fatalf("缺省应是 off：%+v %v", p, err)
	}
	if _, err := e.svc.RefreshIPLists(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.lapiNew(lapiDec("Ip", "192.0.2.77", "ban", "x/ssh-bf", "3h"))
	if _, err := e.svc.SyncCrowdSec(e.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateDefenseRule(e.ctx, DefenseRuleInput{Prefix: "203.0.113.9", Level: 4, TTL: 3 * time.Hour, Note: "灰名单用例"}); err != nil {
		t.Fatal(err)
	}
	b := e.bundle(t)
	if len(greyRules(b)) != 0 || len(b.Rules) != 1 {
		t.Fatalf("off 时不该有灰名单规则：%+v", b.Rules)
	}
}

// enforce：名单（L3）与 CrowdSec（按场景 L2 / L3）都编进包；全部是 Grey 操作、级别只有 2 / 3、TTL 12 小时、不带只观察位。
func TestGreylistEnforceCompilesLevelsAndReasonsPG(t *testing.T) {
	e := newGreyEnv(t)
	if _, err := e.svc.RefreshIPLists(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.lapiNew(
		lapiDec("Ip", "192.0.2.77", "ban", "crowdsecurity/ssh-bf", "3h"),
		lapiDec("Ip", "192.0.2.78", "ban", "crowdsecurity/http-probing", "3h"),
		lapiDec("Range", "192.0.2.0/24", "captcha", "x/y", "3h"),
		lapiDec("Country", "CN", "ban", "x/y", "3h"),
		lapiDec("Range", "192.0.0.0/12", "ban", "x/y", "3h"),
	)
	if _, err := e.svc.SyncCrowdSec(e.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateDefenseRule(e.ctx, DefenseRuleInput{Prefix: "203.0.113.9", Level: 4, TTL: 3 * time.Hour, Note: "灰名单用例"}); err != nil {
		t.Fatal(err)
	}
	e.setPolicy(t, DefenseModeEnforce)
	b := e.bundle(t)
	gr := greyRules(b)
	if len(gr) != 30+3 {
		t.Fatalf("应有名单 30 条 + 决定 3 条（国家范围与过宽范围被忽略），得 %d", len(gr))
	}
	for _, r := range gr {
		if r.Level != defrules.LevelDegrade && r.Level != defrules.LevelTarpit {
			t.Fatalf("灰名单规则级别只能是 2 / 3：%+v", r)
		}
		if r.TTL != greyRuleTTL || r.Reason&defrules.ReasonObserve != 0 || r.ID < greyRuleIDBase {
			t.Fatalf("规则字段不对：%+v", r)
		}
		if a := r.Prefix.Addr(); a.Is4() && r.Prefix.Bits() < 16 {
			t.Fatalf("前缀过宽：%+v", r)
		}
	}
	want := map[string]struct {
		level  uint8
		reason uint16
	}{
		"192.0.2.77/32":  {2, RuleReasonGreyBouncer},
		"192.0.2.78/32":  {3, RuleReasonGreyBouncer},
		"192.0.2.0/24":   {2, RuleReasonGreyBouncer},
		"198.51.0.0/24":  {3, RuleReasonGreyList},
		"198.51.58.0/24": {3, RuleReasonGreyList},
	}
	for p, w := range want {
		r, ok := findRule(b, p)
		if !ok || r.Op != defrules.Grey || r.Level != w.level || r.Reason != w.reason {
			t.Fatalf("%s：期望 L%d 原因 %d，得 %+v（找到=%v）", p, w.level, w.reason, r, ok)
		}
	}
	// 丢弃规则照旧，且只有它是 L4+
	var deny int
	for _, r := range b.Rules {
		if r.Level >= defrules.LevelTemp {
			deny++
			if r.Op != defrules.Deny {
				t.Fatalf("L4 以上只能是丢弃规则：%+v", r)
			}
		}
	}
	if deny != 1 {
		t.Fatalf("应只有手工建的那 1 条丢弃规则：%d", deny)
	}
	// 规则 id 不与丢弃规则、策略规则相撞
	seen := map[uint64]bool{}
	for _, r := range b.Rules {
		if seen[r.ID] {
			t.Fatalf("规则 id 重复：%d", r.ID)
		}
		seen[r.ID] = true
	}
	_, info := currentBundle(t, e.svc, e.ctx)
	if !strings.Contains(strings.Join(info.Notes, "|"), "灰名单策略 enforce：下发 33 条") {
		t.Fatalf("摘要应记灰名单条数：%v", info.Notes)
	}
}

// monitor：全部规则带只观察位（节点只数「本来会降级」，不改分数）。
func TestGreylistMonitorMarksObservePG(t *testing.T) {
	e := newGreyEnv(t)
	if _, err := e.svc.RefreshIPLists(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.setPolicy(t, DefenseModeMonitor)
	gr := greyRules(e.bundle(t))
	if len(gr) != 30 {
		t.Fatalf("得 %d 条", len(gr))
	}
	for _, r := range gr {
		if r.Reason&defrules.ReasonObserve == 0 || r.Reason&^defrules.ReasonObserve != RuleReasonGreyList {
			t.Fatalf("monitor 时应带只观察位：%+v", r)
		}
	}
	// 切回 off：下一个包里没有灰名单
	e.setPolicy(t, DefenseModeOff)
	if n := len(greyRules(e.bundle(t))); n != 0 {
		t.Fatalf("切回 off 后不该再有灰名单：%d", n)
	}
}

// 与豁免重叠的灰名单前缀整条剔掉；内网、过宽、国家范围不会进包。
func TestGreylistRespectsExemptionsAndFloorsPG(t *testing.T) {
	e := newGreyEnv(t)
	e.list.set([]byte("198.51.100.0/24\n198.51.102.0/24\n10.20.0.0/16\n172.16.0.0/12\n100.0.0.0/10\n"), `"v2"`)
	e.svc.lists.extra[0].MinRows = 3
	if _, err := e.svc.RefreshIPLists(e.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateExemption(e.ctx, DefenseExemptionInput{Prefix: "198.51.100.0/25", Note: "自家中转"}); err != nil {
		t.Fatal(err)
	}
	e.setPolicy(t, DefenseModeEnforce)
	b := e.bundle(t)
	if _, ok := findRule(b, "198.51.100.0/24"); ok {
		t.Fatal("与豁免重叠的灰名单前缀不该下发")
	}
	if r, ok := findRule(b, "198.51.102.0/24"); !ok || r.Op != defrules.Grey {
		t.Fatal("没重叠的应下发")
	}
	for _, p := range []string{"10.20.0.0/16", "172.16.0.0/12", "100.0.0.0/10"} {
		if _, ok := findRule(b, p); ok {
			t.Fatalf("%s 不该下发（内网 / 过宽）", p)
		}
	}
	_, info := currentBundle(t, e.svc, e.ctx)
	notes := strings.Join(info.Notes, "|")
	if !strings.Contains(notes, "与豁免重叠") || !strings.Contains(notes, "比 IPv4 /16") {
		t.Fatalf("摘要应说明剔除原因：%v", info.Notes)
	}
}

// 名单拉取的缩水守卫与回滚：残缺数据与大幅缩水都被拒绝，已下发的灰名单照旧。
func TestGreylistListImportShrinkGuardPG(t *testing.T) {
	e := newGreyEnv(t)
	if n, err := e.svc.RefreshIPLists(e.ctx); err != nil || n != 1 {
		t.Fatalf("首次导入：%d %v", n, err)
	}
	e.setPolicy(t, DefenseModeEnforce)
	if n := len(greyRules(e.bundle(t))); n != 30 {
		t.Fatalf("首次应下发 30 条，得 %d", n)
	}
	// 缩水到 8 条：低于下限 20 → 拒绝
	e.list.set(listText(8, "198.51"), `"v2"`)
	if _, err := e.svc.RefreshIPLists(e.ctx); err == nil || !strings.Contains(err.Error(), "规模过小") {
		t.Fatalf("低于下限应被拒绝：%v", err)
	}
	// 缩水到 22 条（低于下限以上但相对旧版缩了 27%，在 60% 内）→ 接受
	e.list.set(listText(22, "198.51"), `"v3"`)
	if n, err := e.svc.RefreshIPLists(e.ctx); err != nil || n != 1 {
		t.Fatalf("合理缩水应接受：%d %v", n, err)
	}
	// 再从 22 缩到 20 以下的任何数据都被下限挡住；这里验证相对缩水：先涨到 100 再缩到 30（缩水 70% > 60%）
	e.list.set(listText(100, "198.52"), `"v4"`)
	if _, err := e.svc.RefreshIPLists(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.list.set(listText(30, "198.52"), `"v5"`)
	if _, err := e.svc.RefreshIPLists(e.ctx); err == nil || !strings.Contains(err.Error(), "缩水") {
		t.Fatalf("相对旧版缩水过多应被拒绝：%v", err)
	}
	if n := len(greyRules(e.bundle(t))); n != 100 {
		t.Fatalf("被拒绝的数据不该影响已下发的灰名单：%d", n)
	}
	// 坏数据整份拒绝
	e.list.set([]byte("198.52.0.0/24\nnot-an-ip\n"), `"v6"`)
	if _, err := e.svc.RefreshIPLists(e.ctx); err == nil {
		t.Fatal("有坏行应整份拒绝")
	}
	// 过宽的前缀整份拒绝（0.0.0.0/0 一条就能把所有人放进灰名单）
	e.list.set([]byte("0.0.0.0/0\n"), `"v7"`)
	if _, err := e.svc.RefreshIPLists(e.ctx); err == nil {
		t.Fatal("过宽的前缀应整份拒绝")
	}
}

// 灰名单名单不是 Tor / 云名单：不参与来源分类。
func TestGreylistListsDoNotAffectClassificationPG(t *testing.T) {
	e := newGreyEnv(t)
	if _, err := e.svc.RefreshIPLists(e.ctx); err != nil {
		t.Fatal(err)
	}
	if tor, cloud := e.svc.ListHits(e.ctx, netip.MustParseAddr("198.51.0.9")); tor || cloud != "" {
		t.Fatalf("灰名单命中不该被当成 Tor 或云：tor=%v cloud=%q", tor, cloud)
	}
	st, err := e.svc.GreylistStatus(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Lists) != 1 || st.Lists[0].Name != "grey_scanners" || !st.Lists[0].Loaded || !st.CrowdSecConfigured {
		t.Fatalf("状态不对：%+v", st)
	}
	raw, _ := json.Marshal(st)
	if strings.Contains(string(raw), "bouncer-key-xyz") {
		t.Fatalf("状态里不能出现密钥：%s", raw)
	}
}

// CrowdSec 同步：第一次与出错之后用 startup=true，平时用增量；失败不清空已有集合；条目进规则包；带正确的密钥头。
func TestSyncCrowdSecStartupIncrementalAndFailurePG(t *testing.T) {
	e := newGreyEnv(t)
	clk := time.Now().UTC().Truncate(time.Second)
	clockAt(e.svc, clk)
	e.lapiNew(lapiDec("Ip", "192.0.2.77", "ban", "x/ssh-bf", "3h"))
	if changed, err := e.svc.SyncCrowdSec(e.ctx); err != nil || !changed {
		t.Fatalf("首次同步：%v %v", changed, err)
	}
	e.lapiBody.Store(`{"new":[` + lapiDec("Ip", "192.0.2.78", "ban", "x/ssh-bf", "3h") + `],"deleted":[` + lapiDec("Ip", "192.0.2.77", "ban", "x/ssh-bf", "") + `]}`)
	if changed, err := e.svc.SyncCrowdSec(e.ctx); err != nil || !changed {
		t.Fatalf("增量：%v %v", changed, err)
	}
	if key, _ := e.lapiKey.Load().(string); key != "bouncer-key-xyz" {
		t.Fatalf("请求头里的密钥不对：%q", key)
	}
	e.lapiBody.Store(`{"new":null,"deleted":null}`)
	if changed, err := e.svc.SyncCrowdSec(e.ctx); err != nil || changed {
		t.Fatalf("没变化：%v %v", changed, err)
	}
	// 失败：返回错误、不清集合；下一次回到 startup=true
	e.lapiStatus.Store(500)
	if _, err := e.svc.SyncCrowdSec(e.ctx); err == nil || strings.Contains(err.Error(), "bouncer-key-xyz") {
		t.Fatalf("应报错且不含密钥：%v", err)
	}
	if st, _ := e.svc.GreylistStatus(e.ctx); st.CrowdSecEntries != 1 || st.CrowdSecLastError == "" {
		t.Fatalf("失败不该清集合，且应记错误：%+v", st)
	}
	e.lapiStatus.Store(0)
	e.lapiNew(lapiDec("Ip", "192.0.2.90", "ban", "x/ssh-bf", "3h"))
	if _, err := e.svc.SyncCrowdSec(e.ctx); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.svc.GreylistStatus(e.ctx); st.CrowdSecEntries != 1 || st.CrowdSecLastError != "" || st.CrowdSecSyncedAt == nil {
		t.Fatalf("恢复后应是全量替换且清掉错误：%+v", st)
	}
	// 距上次全量超过 6 小时：再来一次全量
	clockAt(e.svc, clk.Add(crowdsecFullResync+time.Minute))
	if _, err := e.svc.SyncCrowdSec(e.ctx); err != nil {
		t.Fatal(err)
	}
	clockAt(e.svc, clk.Add(crowdsecFullResync+2*time.Minute))
	if _, err := e.svc.SyncCrowdSec(e.ctx); err != nil {
		t.Fatal(err)
	}
	got, _ := e.lapiStartup.Load().([]bool)
	want := []bool{true, false, false, false, true, true, false}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("startup 序列 %v，期望 %v", got, want)
	}
}

// 没配置 CrowdSec：同步什么都不做，不发请求。
func TestSyncCrowdSecNotConfiguredPG(t *testing.T) {
	svc, _, ctx, _ := newRulesEnv(t)
	if changed, err := svc.SyncCrowdSec(ctx); err != nil || changed {
		t.Fatalf("没配置时应当什么都不做：%v %v", changed, err)
	}
	if st, err := svc.GreylistStatus(ctx); err != nil || st.CrowdSecConfigured {
		t.Fatalf("状态不对：%+v %v", st, err)
	}
}

// 无论 LAPI 返回什么类型 / 场景 / 时长：编进包里的灰名单规则只有 L2 / L3，且没有一条丢弃规则来自它。
func TestGreylistNeverProducesDenyPG(t *testing.T) {
	e := newGreyEnv(t)
	var ds []string
	for i, typ := range []string{"ban", "captcha", "throttle", "BAN", "remediation", "allow"} {
		for j, sc := range []string{"x/ssh-bf", "x/portscan", "x/http-probing", "permanent-ban", "L5"} {
			ds = append(ds, lapiDec("Ip", fmt.Sprintf("192.0.2.%d", 10+i*5+j), typ, sc, "8760h"))
		}
	}
	ds = append(ds, lapiDec("Range", "192.0.0.0/8", "ban", "x/y", "8760h"), lapiDec("Range", "0.0.0.0/0", "ban", "x/y", "8760h"))
	e.lapiNew(ds...)
	if _, err := e.svc.SyncCrowdSec(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.setPolicy(t, DefenseModeEnforce)
	b := e.bundle(t)
	if len(b.Rules) != 30 {
		t.Fatalf("应有 30 条（过宽的范围被忽略），得 %d", len(b.Rules))
	}
	for _, r := range b.Rules {
		if r.Op != defrules.Grey || r.Level < 2 || r.Level > 3 || r.TTL > defrules.MaxGreyTTL {
			t.Fatalf("灰名单规则越界：%+v", r)
		}
	}
}

// 灰名单超过单包上限：按级别截断，高级别的留下，且给出提示。
func TestGreylistCapKeepsHigherLevelsPG(t *testing.T) {
	e := newGreyEnv(t)
	cands := make([]crowdsec.Decision, 0, greyMaxRules+500)
	for i := 0; i < greyMaxRules+500; i++ {
		cands = append(cands, crowdsec.Decision{Scope: "Ip", Value: fmt.Sprintf("%d.%d.%d.1", 11+i>>16, i>>8&255, i&255), Type: "ban", Scenario: "x/ssh-bf", Duration: "3h"})
	}
	e.svc.grey.store.Apply(crowdsec.Stream{New: cands}, true, e.svc.now())
	e.svc.grey.store.Apply(crowdsec.Stream{New: []crowdsec.Decision{{Scope: "Ip", Value: "192.0.2.200", Type: "ban", Scenario: "x/portscan", Duration: "3h"}}}, false, e.svc.now())
	e.setPolicy(t, DefenseModeEnforce)
	b := e.bundle(t)
	gr := greyRules(b)
	if len(gr) != greyMaxRules {
		t.Fatalf("应截断到 %d，得 %d", greyMaxRules, len(gr))
	}
	if r, ok := findRule(b, "192.0.2.200/32"); !ok || r.Level != 3 {
		t.Fatal("截断时高级别的应当保留")
	}
	_, info := currentBundle(t, e.svc, e.ctx)
	if !strings.Contains(strings.Join(info.Notes, "|"), "已按级别与名单顺序截断") {
		t.Fatalf("应提示截断：%v", info.Notes)
	}
}

// 相同输入不重复出新包；灰名单内容变了才出。
func TestGreylistPublishIsIdempotentPG(t *testing.T) {
	e := newGreyEnv(t)
	if _, err := e.svc.RefreshIPLists(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.setPolicy(t, DefenseModeEnforce)
	// 切策略时已经自动签发过一次
	cur, ok, err := e.svc.CurrentDefenseBundle(e.ctx)
	if err != nil || !ok {
		t.Fatalf("切策略后应已签发：%v %v", ok, err)
	}
	r1 := PublishResult{Seq: cur.Seq}
	r2, err := e.svc.PublishDefenseRules(e.ctx)
	if err != nil || r2.Changed || r2.Seq != r1.Seq {
		t.Fatalf("输入没变不该出新包：%+v %v", r2, err)
	}
	e.lapiNew(lapiDec("Ip", "192.0.2.77", "ban", "x/ssh-bf", "3h"))
	if _, err := e.svc.SyncCrowdSec(e.ctx); err != nil {
		t.Fatal(err)
	}
	if r3, err := e.svc.PublishDefenseRules(e.ctx); err != nil || !r3.Changed || r3.Seq != r1.Seq+1 {
		t.Fatalf("灰名单内容变了应出新包：%+v %v", r3, err)
	}
}

// 策略更新：原因选填、超长拒绝、写了进审计；greylist 切 enforce 不需要误判回放闸门；未知键走不到这里（handler 拒绝）。
func TestGreylistPolicyUpdateAuditsAndValidatesPG(t *testing.T) {
	e := newGreyEnv(t)
	if _, err := e.svc.UpdateDefensePolicyGreylist(e.ctx, DefenseModeEnforce, strings.Repeat("改", 201)); err == nil {
		t.Fatal("原因超长应当拒绝")
	}
	if _, err := e.svc.UpdateDefensePolicyGreylist(e.ctx, "bogus", "x"); err == nil {
		t.Fatal("不认识的模式应当拒绝")
	}
	p, err := e.svc.UpdateDefensePolicyGreylist(e.ctx, DefenseModeEnforce, "  升级完所有节点  ")
	if err != nil || p.Key != PolicyGreylist || p.Mode != DefenseModeEnforce || p.Note != "升级完所有节点" || p.Revision != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	// 国内机房策略不受影响
	if cn, err := e.svc.DefensePolicyCN(e.ctx); err != nil || cn.Key != PolicyCNDatacenter || cn.Mode == DefenseModeEnforce {
		t.Fatalf("国内机房策略不该被连带改动：%+v %v", cn, err)
	}
}

// 配置校验。
func TestGreylistConfigValidation(t *testing.T) {
	ok := GreylistConfig{Lists: []GreylistList{{Name: "scanners", URL: "https://lists.example.com/s.txt", Level: 3}}, CrowdSecURL: "http://127.0.0.1:8080", CrowdSecKey: "k"}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (GreylistConfig{}).Validate(); err != nil {
		t.Fatalf("空配置合法：%v", err)
	}
	mut := func(f func(*GreylistConfig)) GreylistConfig {
		c := ok
		c.Lists = append([]GreylistList(nil), ok.Lists...)
		f(&c)
		return c
	}
	bad := map[string]GreylistConfig{
		"名字大写":     mut(func(c *GreylistConfig) { c.Lists[0].Name = "Scanners" }),
		"名字空":      mut(func(c *GreylistConfig) { c.Lists[0].Name = "" }),
		"名字以下划线开头": mut(func(c *GreylistConfig) { c.Lists[0].Name = "_x" }),
		"名字过长":     mut(func(c *GreylistConfig) { c.Lists[0].Name = strings.Repeat("a", 25) }),
		"名字重复":     mut(func(c *GreylistConfig) { c.Lists = append(c.Lists, c.Lists[0]) }),
		"级别 1":     mut(func(c *GreylistConfig) { c.Lists[0].Level = 1 }),
		"级别 4（丢弃）": mut(func(c *GreylistConfig) { c.Lists[0].Level = 4 }),
		"级别 5（封禁）": mut(func(c *GreylistConfig) { c.Lists[0].Level = 5 }),
		"http 地址":  mut(func(c *GreylistConfig) { c.Lists[0].URL = "http://lists.example.com/s.txt" }),
		"地址含空白":    mut(func(c *GreylistConfig) { c.Lists[0].URL = "https://lists.example.com/a b" }),
		"只配 URL":   mut(func(c *GreylistConfig) { c.CrowdSecKey = "" }),
		"只配密钥":     mut(func(c *GreylistConfig) { c.CrowdSecURL = "" }),
		"名单太多": mut(func(c *GreylistConfig) {
			for i := 0; i < greyMaxLists; i++ {
				c.Lists = append(c.Lists, GreylistList{Name: fmt.Sprintf("l%d", i), URL: "https://x.example.com/l", Level: 2})
			}
		}),
	}
	for name, c := range bad {
		if err := c.Validate(); err == nil {
			t.Errorf("%s：应当拒绝", name)
		}
	}
	// UseGreylist 对不合法的 CrowdSec 地址也拒绝，且不改已有设置
	svc := New(nil, nil, nil, nil)
	if err := svc.UseGreylist(GreylistConfig{CrowdSecURL: "ftp://x", CrowdSecKey: "k"}, nil); err == nil || svc.grey.client != nil {
		t.Fatalf("不合法的 LAPI 地址应拒绝：%v", err)
	}
	if err := svc.UseGreylist(ok, nil); err != nil || svc.grey.client == nil || len(svc.lists.extra) != 1 || svc.lists.extra[0].Name != "grey_scanners" || svc.lists.extra[0].Grey != 3 {
		t.Fatalf("合法配置应装入：%v", err)
	}
	if srcs, _, _ := svc.lists.config(); len(srcs) != len(defaultIPLists)+1 {
		t.Fatalf("基础名单之外应附上灰名单名单：%d", len(srcs))
	}
}
