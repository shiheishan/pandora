package service

// 总览的结论层（面板 B 批，2026-11-09）：先说「有没有事、是谁的事」，再给数。
// 全部由已有的表读出来（节点状态、小时汇总、规则表、开关），不新建表；判定是纯函数，告警任务（defense_alerts.go）
// 的激增判定直接复用，两边不会说两套话。

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/security/repo"
)

// 结论的严重程度，前端按它配色：bad 红、warn 橙、info 蓝、ok 绿。
const (
	AttentionOK   = "ok"
	AttentionInfo = "info"
	AttentionWarn = "warn"
	AttentionBad  = "bad"
)

// 每台服务器的结论码（前端只认这些码，文案由面板生成）。
const (
	VerdictOK              = "ok"
	VerdictOffline         = "offline"
	VerdictTripped         = "tripped"
	VerdictBreaker         = "breaker"
	VerdictRulesRejected   = "rules_rejected"
	VerdictFWHelperError   = "fw_helper_error"
	VerdictFWNoHelper      = "fw_no_helper"
	VerdictFWTruncated     = "fw_truncated"
	VerdictSettingsPending = "settings_pending"
	VerdictSettingsUnknown = "settings_unknown"
)

// DefenseVerdict 是一台服务器此刻的一句话结论。
type DefenseVerdict struct {
	ServerID uuid.UUID
	Name     string
	Code     string
	Severity string
	Summary  string
}

// DefenseAttentionItem 是「需要你看的」里的一条：稳定键（前端做 key）、严重程度、一句话、该去哪个子页看。
type DefenseAttentionItem struct {
	Key      string
	Severity string
	Text     string
	// Target 是节点防御页的子页：overview / rules / settings。
	Target string
}

// DefenseAttention 是总览顶部的结论层。
type DefenseAttention struct {
	// Items 按严重程度排好（bad → warn → info），没事时为空。
	Items []DefenseAttentionItem
	// Servers 每台一条，与总览的 servers 同序。
	Servers []DefenseVerdict
	// 几个给人看的数：待确认的 L5 提议、24 小时内自动建的规则、此刻生效的规则、陌生来源里评分 ≥ high 且还没被处置的个数。
	PendingL5, AutoRules24h, ActiveRules, HighRiskOpen int
	// Surge 是来源激增（与告警任务同一判定），没有为 nil。
	Surge *DefenseAlert
}

// attentionInput 是结论层的全部输入，都是已经读出来的数据。
type attentionInput struct {
	Now       time.Time
	Servers   []repo.DefenseServerRow
	Effective map[uuid.UUID]repo.DefenseEffRow
	Global    DefenseSettings
	// Hours 是最近 25 小时的每小时合计（激增判定要上一整点小时 + 之前 24 小时）。
	Hours        []repo.DefenseHourRow
	Rules        repo.DefenseRuleCounts
	HighRiskOpen int
}

// defenseAttention 是纯函数：由输入得出结论层。
func defenseAttention(in attentionInput) DefenseAttention {
	out := DefenseAttention{
		PendingL5: int(in.Rules.Pending), AutoRules24h: int(in.Rules.AutoSince), ActiveRules: int(in.Rules.Active),
		HighRiskOpen: in.HighRiskOpen, Servers: make([]DefenseVerdict, 0, len(in.Servers)),
	}
	if out.PendingL5 > 0 {
		out.Items = append(out.Items, DefenseAttentionItem{
			Key: "pending_l5", Severity: AttentionWarn, Target: "rules",
			Text: fmt.Sprintf("%d 条长期封禁（L5）提议等你确认：自动只封到 24 小时，封更久必须有人看过证据", out.PendingL5),
		})
	}
	for _, r := range in.Servers {
		v := serverVerdict(r, in.Effective, in.Global, in.Now)
		out.Servers = append(out.Servers, v)
		if v.Severity == AttentionOK {
			continue
		}
		target := "overview"
		switch v.Code {
		case VerdictBreaker, VerdictRulesRejected:
			target = "rules"
		case VerdictSettingsPending, VerdictSettingsUnknown:
			target = "settings"
		}
		out.Items = append(out.Items, DefenseAttentionItem{Key: "server:" + r.ServerID.String(), Severity: v.Severity, Target: target, Text: v.Name + "：" + v.Summary})
	}
	if a, ok := surgeAlert(in.Hours, in.Now); ok {
		out.Surge = &a
		out.Items = append(out.Items, DefenseAttentionItem{Key: a.Key, Severity: AttentionWarn, Target: "overview", Text: a.Title + "：" + a.Detail})
	}
	if out.HighRiskOpen > 0 {
		out.Items = append(out.Items, DefenseAttentionItem{
			Key: "high_risk", Severity: AttentionInfo, Target: "overview",
			Text: fmt.Sprintf("%d 个陌生来源评分到了 high 以上、还没有生效的规则：决策引擎只在 severe 才自动封，要不要手工封看排行里的原因", out.HighRiskOpen),
		})
	}
	if out.AutoRules24h > 0 {
		out.Items = append(out.Items, DefenseAttentionItem{
			Key: "auto_rules", Severity: AttentionInfo, Target: "rules",
			Text: fmt.Sprintf("24 小时内决策引擎自动建了 %d 条规则，此刻共 %d 条规则在生效", out.AutoRules24h, out.ActiveRules),
		})
	}
	sort.SliceStable(out.Items, func(i, j int) bool { return severityRank(out.Items[i].Severity) < severityRank(out.Items[j].Severity) })
	return out
}

func severityRank(s string) int {
	switch s {
	case AttentionBad:
		return 0
	case AttentionWarn:
		return 1
	case AttentionInfo:
		return 2
	}
	return 3
}

// serverVerdict 给一台服务器下结论，只取最要紧的一条：失联（之后的数据都是旧的）> 熄火 > 断路器 > 拒收规则包 >
// 内核层助手故障 > 放行名单满 > 开关待应用 > 没应用过开关 > 正常。
func serverVerdict(r repo.DefenseServerRow, eff map[uuid.UUID]repo.DefenseEffRow, global DefenseSettings, now time.Time) DefenseVerdict {
	v := DefenseVerdict{ServerID: r.ServerID, Name: r.ServerName}
	wantRev := global.Revision
	if e, ok := eff[r.ServerID]; ok {
		wantRev = e.PushRevision
	}
	switch {
	case now.Sub(r.ReportedAt) > alertFresh:
		v.Code, v.Severity = VerdictOffline, AttentionWarn
		v.Summary = fmt.Sprintf("超过 %d 分钟没有上报（最后一次 %s）；下面的计数是它最后一次的状态", int(alertFresh.Minutes()), agoText(now.Sub(r.ReportedAt)))
	case r.Tripped:
		v.Code, v.Severity = VerdictTripped, AttentionBad
		v.Summary = fmt.Sprintf("防御层已熄火：累计 panic %d 次后停止一切防御动作，这台机器等于没有防御；升级到修复版本后重启节点", r.Panics)
	case r.BreakerTrips > 0:
		v.Code, v.Severity = VerdictBreaker, AttentionBad
		v.Summary = fmt.Sprintf("断路器拦下规则包 %d 次：有规则会命中大量近 7 天认证成功的来源，节点仍在用第 %d 版；把刚改的策略切回仅观察或撤销新规则", r.BreakerTrips, r.RulesSeq)
	case r.RulesRejected > 0: // 断路器拦下的也计在拒收里，但上一条已先判
		v.Code, v.Severity = VerdictRulesRejected, AttentionWarn
		v.Summary = fmt.Sprintf("拒收规则包 %d 次（验签、格式或节点版本太旧），停在第 %d 版；多半要先升级节点", r.RulesRejected, r.RulesSeq)
	case r.KernelFW == "helper_error":
		v.Code, v.Severity = VerdictFWHelperError, AttentionWarn
		v.Summary = "内核层助手没能应用最新规则，内核里仍是上一份；到节点上看 journalctl -u pandora-native-defense"
	case r.KernelFW == "no_helper":
		v.Code, v.Severity = VerdictFWNoHelper, AttentionWarn
		v.Summary = "内核层助手没装或规则目录不可写，端口扫描只在进程内防御；重跑安装命令并加 --kernel-defense"
	case r.KernelFW == "truncated":
		v.Code, v.Severity = VerdictFWTruncated, AttentionWarn
		v.Summary = "内核层放行名单已满：这一轮只标记、不丢包，真用户不会被误伤，但内核层拦截暂时没生效"
	case r.AppliedRevision == 0:
		v.Code, v.Severity = VerdictSettingsUnknown, AttentionInfo
		v.Summary = "还没应用过面板下发的开关（节点版本较旧，或刚连上），按它本地的 defense.json 运行"
	case r.AppliedRevision < wantRev:
		v.Code, v.Severity = VerdictSettingsPending, AttentionInfo
		v.Summary = fmt.Sprintf("开关第 %d 版待应用，节点停在第 %d 版；它在线时会很快跟上", wantRev, r.AppliedRevision)
	default:
		v.Code, v.Severity = VerdictOK, AttentionOK
		v.Summary = fmt.Sprintf("正常：%s 模式，%d 条规则在节点上生效，%d 分钟前上报", modeText(r.Mode), r.RulesActive, int(now.Sub(r.ReportedAt).Minutes()))
	}
	return v
}

func modeText(mode string) string {
	switch mode {
	case "enforce":
		return "强制执行"
	case "monitor":
		return "仅观察"
	case "off":
		return "关闭"
	}
	return mode
}

// agoText 把时长说成「N 分钟前 / N 小时前 / N 天前」。
func agoText(d time.Duration) string {
	switch {
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + " 分钟前"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d.Hours())) + " 小时前"
	}
	return strconv.Itoa(int(d.Hours()/24)) + " 天前"
}
