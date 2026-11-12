package service

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/security/repo"
)

func attnServer(name string, reportedAgo time.Duration, now time.Time) repo.DefenseServerRow {
	return repo.DefenseServerRow{ServerID: uuid.New(), ServerName: name, BootID: "b", ReportedAt: now.Add(-reportedAgo), Mode: "enforce", RulesSeq: 7, RulesActive: 3, AppliedRevision: 5, KernelFW: "ok"}
}

// 每台服务器只取最要紧的一条结论，顺序：失联 > 熄火 > 断路器 > 拒收 > 助手故障 > 没装助手 > 名单满 > 没应用过开关 > 待应用 > 正常。
func TestServerVerdictPrecedence(t *testing.T) {
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	global := DefenseSettings{Revision: 5}
	cases := []struct {
		name     string
		mutate   func(r *repo.DefenseServerRow)
		code     string
		severity string
		contains string
	}{
		{"offline beats tripped", func(r *repo.DefenseServerRow) { r.ReportedAt = now.Add(-16 * time.Minute); r.Tripped = true }, VerdictOffline, AttentionWarn, "16 分钟前"},
		{"tripped beats breaker", func(r *repo.DefenseServerRow) { r.Tripped = true; r.Panics = 9; r.BreakerTrips = 2 }, VerdictTripped, AttentionBad, "panic 9 次"},
		{"breaker beats rejected", func(r *repo.DefenseServerRow) { r.BreakerTrips = 2; r.RulesRejected = 5 }, VerdictBreaker, AttentionBad, "拦下规则包 2 次"},
		{"rejected", func(r *repo.DefenseServerRow) { r.RulesRejected = 5 }, VerdictRulesRejected, AttentionWarn, "拒收规则包 5 次"},
		{"rejected only counts beyond breaker", func(r *repo.DefenseServerRow) { r.RulesRejected = 2; r.BreakerTrips = 2 }, VerdictBreaker, AttentionBad, ""},
		{"helper error", func(r *repo.DefenseServerRow) { r.KernelFW = "helper_error" }, VerdictFWHelperError, AttentionWarn, "journalctl"},
		{"no helper", func(r *repo.DefenseServerRow) { r.KernelFW = "no_helper" }, VerdictFWNoHelper, AttentionWarn, "--kernel-defense"},
		{"truncated", func(r *repo.DefenseServerRow) { r.KernelFW = "truncated" }, VerdictFWTruncated, AttentionWarn, "放行名单已满"},
		{"never applied", func(r *repo.DefenseServerRow) { r.AppliedRevision = 0 }, VerdictSettingsUnknown, AttentionInfo, "defense.json"},
		{"pending", func(r *repo.DefenseServerRow) { r.AppliedRevision = 4 }, VerdictSettingsPending, AttentionInfo, "第 5 版待应用"},
		{"ok", func(*repo.DefenseServerRow) {}, VerdictOK, AttentionOK, "强制执行"},
		{"off / idle kernel are fine", func(r *repo.DefenseServerRow) { r.KernelFW = "idle" }, VerdictOK, AttentionOK, "3 条规则"},
	}
	for _, c := range cases {
		r := attnServer("jp", 2*time.Minute, now)
		c.mutate(&r)
		v := serverVerdict(r, nil, global, now)
		if v.Code != c.code || v.Severity != c.severity || !strings.Contains(v.Summary, c.contains) {
			t.Errorf("%s: 得 %s/%s %q，要 %s/%s 含 %q", c.name, v.Code, v.Severity, v.Summary, c.code, c.severity, c.contains)
		}
	}
}

// 待应用按这台服务器的有效修订号（有池覆盖时比全局大）判断，不按全局。
func TestServerVerdictUsesEffectiveRevision(t *testing.T) {
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	r := attnServer("hk", time.Minute, now)
	r.AppliedRevision = 5
	eff := map[uuid.UUID]repo.DefenseEffRow{r.ServerID: {ServerID: r.ServerID, PushRevision: 6, Pools: 1}}
	if v := serverVerdict(r, eff, DefenseSettings{Revision: 5}, now); v.Code != VerdictSettingsPending || !strings.Contains(v.Summary, "第 6 版") {
		t.Fatalf("应按有效修订号 6 判待应用：%+v", v)
	}
	if v := serverVerdict(r, nil, DefenseSettings{Revision: 5}, now); v.Code != VerdictOK {
		t.Fatalf("没有覆盖时按全局 5 判正常：%+v", v)
	}
}

// 结论层：待确认 L5、节点结论、激增、高风险、自动规则各成一条，按严重程度排序；没事时为空。
func TestDefenseAttentionItems(t *testing.T) {
	now := time.Date(2026, 11, 9, 12, 30, 0, 0, time.UTC)
	ok := attnServer("ok-node", time.Minute, now)
	bad := attnServer("bad-node", time.Minute, now)
	bad.Tripped = true
	pending := attnServer("pending-node", time.Minute, now)
	pending.AppliedRevision = 4
	// 激增：上一整点小时 5000 条，之前 24 小时每小时 100 条
	var hours []repo.DefenseHourRow
	last := now.Truncate(time.Hour).Add(-time.Hour)
	for i := 1; i <= 24; i++ {
		hours = append(hours, repo.DefenseHourRow{Hour: last.Add(-time.Duration(i) * time.Hour), Events: 100})
	}
	hours = append(hours, repo.DefenseHourRow{Hour: last, Events: 5000})

	got := defenseAttention(attentionInput{
		Now: now, Servers: []repo.DefenseServerRow{ok, bad, pending}, Global: DefenseSettings{Revision: 5}, Hours: hours,
		Rules: repo.DefenseRuleCounts{Pending: 2, Active: 9, AutoSince: 4}, HighRiskOpen: 3,
	})
	if got.PendingL5 != 2 || got.ActiveRules != 9 || got.AutoRules24h != 4 || got.HighRiskOpen != 3 || got.Surge == nil {
		t.Fatalf("计数不对：%+v", got)
	}
	if len(got.Servers) != 3 || got.Servers[0].Code != VerdictOK || got.Servers[1].Code != VerdictTripped || got.Servers[2].Code != VerdictSettingsPending {
		t.Fatalf("每台一条结论、同序：%+v", got.Servers)
	}
	var keys []string
	for _, it := range got.Items {
		keys = append(keys, it.Key+"="+it.Severity)
	}
	want := []string{
		"server:" + bad.ServerID.String() + "=bad",
		"pending_l5=warn", "surge:" + strconv.FormatInt(last.Unix(), 10) + "=warn",
		"server:" + pending.ServerID.String() + "=info", "high_risk=info", "auto_rules=info",
	}
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Fatalf("事项与排序不对：\n得 %v\n要 %v", keys, want)
	}
	for _, it := range got.Items {
		switch {
		case it.Key == "pending_l5" && it.Target != "rules":
			t.Errorf("待确认提议应指向 rules：%+v", it)
		case strings.HasPrefix(it.Key, "server:") && it.Severity == AttentionInfo && it.Target != "settings":
			t.Errorf("开关待应用应指向 settings：%+v", it)
		case it.Key == "auto_rules" && !strings.Contains(it.Text, "4 条规则") || it.Key == "auto_rules" && !strings.Contains(it.Text, "9 条规则"):
			t.Errorf("自动规则文案要带两个数：%+v", it)
		}
	}

	quiet := defenseAttention(attentionInput{Now: now, Servers: []repo.DefenseServerRow{ok}, Global: DefenseSettings{Revision: 5}})
	if len(quiet.Items) != 0 || quiet.Surge != nil || len(quiet.Servers) != 1 || quiet.Servers[0].Severity != AttentionOK {
		t.Fatalf("一切正常时不该有事项：%+v", quiet)
	}
}
