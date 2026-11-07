package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// xbNode 是 Xboard 节点导出的一行（NDJSON，只读导出脚本生成，不含协议配置与密钥）。
type xbNode struct {
	ID          int64    `json:"id"`
	Type        string   `json:"type"`
	Name        string   `json:"name"`
	Rate        string   `json:"rate"`
	Sort        int      `json:"sort"`
	Show        int      `json:"show"`
	Enabled     *int     `json:"enabled"`
	MachineID   *int64   `json:"machine_id"`
	MachineName string   `json:"machine_name"`
	GroupIDs    []int64  `json:"group_ids"`
	Tags        []string `json:"tags"`
	Host        string   `json:"host"`
	Port        string   `json:"port"`
	ServerPort  int      `json:"server_port"`
	// ProtocolSettings 是 Xboard 的协议配置原文（含密钥），草稿沿用它；面板的协议配置与 Xboard 同名同形，校验不过的会在报告里列出
	ProtocolSettings json.RawMessage `json:"protocol_settings"`
}

// pdNode 是面板里一个现有节点的对照视图。
type pdNode struct {
	ID         uuid.UUID
	RowVersion int64
	Name       string
	Display    string
	Status     string // draft / active / disabled / retired
	Sort       int
	Rate       decimal.Decimal
	Tags       []string
	PoolIDs    []uuid.UUID
}

// 对每个 Xboard 节点的处置。
const (
	xbnUpdate = "update" // 面板里已有同名节点：搬排序、倍率、标签、权限组
	xbnDraft  = "draft"  // 面板里没有：建成草稿（不下发）
	xbnSkip   = "skip"
)

// xbNodeAction 是一个 Xboard 节点的演练结论。
type xbNodeAction struct {
	XB     xbNode
	Kind   string
	Reason string // skip 的原因，或 draft 的备注
	// update
	Existing *pdNode
	Diffs    []string
	SetSort  *int
	SetRate  *decimal.Decimal
	SetTags  *[]string // 并集后的完整标签
	AddPools []uuid.UUID
	Extra    []string // 面板有、Xboard 对应组里没有的权限组（只报告，不删）
	// draft
	Name       string
	Country    string
	PoolIDs    []uuid.UUID
	Rate       decimal.Decimal
	Tags       []string
	Config     json.RawMessage // 转成面板格式的协议配置
	ServerName string          // 同名服务器（只报告，草稿不绑定）
	RelayHost  string
	RelayPort  int
}

// xbNodePlanIn 是规划的输入。
type xbNodePlanIn struct {
	XB       []xbNode
	Existing []pdNode
	Pools    map[int64]uuid.UUID // Xboard 组 id → 面板权限组 id
	Servers  map[string]string   // 规整后的服务器名 → 服务器名（只用来报告）
	// SkipRelayHosts 里的入口地址不建中转（例如要靠订阅网关改写的占位域名，直接用会连不上）
	SkipRelayHosts []string
}

// normNodeName 去掉所有非字母数字（含旗帜 emoji、空格、标点）并转小写，用来按名字对节点。
func normNodeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// flagCountry 取名字开头的旗帜 emoji（两个区域指示符）对应的国家码；没有返回空。
func flagCountry(s string) string {
	rs := []rune(strings.TrimSpace(s))
	if len(rs) < 2 {
		return ""
	}
	const base = 0x1F1E6
	a, b := rs[0]-base, rs[1]-base
	if a < 0 || a > 25 || b < 0 || b > 25 {
		return ""
	}
	return string([]rune{'A' + a, 'A' + b})
}

// cleanNodeName 去掉名字开头的旗帜与空白，面板里的名字不带旗帜（国家码单独存）。
func cleanNodeName(s string) string {
	rs := []rune(strings.TrimSpace(s))
	if flagCountry(s) != "" {
		rs = rs[2:]
	}
	return strings.TrimSpace(string(rs))
}

// xbShown 是 Xboard 里「对用户显示且启用」的节点。
func xbShown(n xbNode) bool { return n.Show == 1 && n.Enabled != nil && *n.Enabled == 1 }

func uuidSet(ids []uuid.UUID) map[uuid.UUID]bool {
	m := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		m[id] = true
	}
	return m
}

// mappedPools 把 Xboard 组 id 换成面板权限组 id；映射里没有的组 id 单独返回。
func mappedPools(groups []int64, m map[int64]uuid.UUID) (ids []uuid.UUID, unmapped []int64) {
	seen := map[uuid.UUID]bool{}
	for _, g := range groups {
		id, ok := m[g]
		if !ok {
			unmapped = append(unmapped, g)
			continue
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, unmapped
}

func unionTags(a, b []string) []string {
	out := slices.Clone(a)
	for _, t := range b {
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func parsePort(raw string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	return n, err == nil && n >= 1 && n <= 65535
}

// planXbNodes 对每个 Xboard 节点给出处置，纯函数。规则：
//   - 面板里按规整名字对上的（优先没退役的；同名多个没退役的算含糊）：搬排序，倍率不同则改，标签取并集，权限组只补不删；
//   - 对不上且「显示且启用」：没有落地机登记的（蜜罐）先不迁，其余建草稿，入口地址与端口记成中转；
//   - 对不上且隐藏或停用：不迁。
func planXbNodes(in xbNodePlanIn) []xbNodeAction {
	byName := map[string][]*pdNode{}
	for i := range in.Existing {
		e := &in.Existing[i]
		for _, k := range []string{normNodeName(e.Name), normNodeName(e.Display)} {
			if k != "" && !slices.Contains(byName[k], e) {
				byName[k] = append(byName[k], e)
			}
		}
	}
	usedNames := map[string]bool{}
	out := make([]xbNodeAction, 0, len(in.XB))
	for _, x := range in.XB {
		a := xbNodeAction{XB: x}
		want, unmapped := mappedPools(x.GroupIDs, in.Pools)
		rate, rerr := decimal.NewFromString(strings.TrimSpace(x.Rate))
		cands := byName[normNodeName(x.Name)]
		live := make([]*pdNode, 0, len(cands))
		for _, c := range cands {
			if c.Status != "retired" {
				live = append(live, c)
			}
		}
		switch {
		case len(live) > 1:
			a.Kind, a.Reason = xbnSkip, fmt.Sprintf("面板里有 %d 个同名的在用节点，含糊，需人工对", len(live))
		case len(live) == 1:
			a.Kind, a.Existing = xbnUpdate, live[0]
			planUpdate(&a, want, rate, rerr == nil)
		case len(cands) > 0:
			a.Kind, a.Reason = xbnSkip, "面板里同名的节点都已退役，需人工决定是恢复还是新建"
		case !xbShown(x):
			a.Kind, a.Reason = xbnSkip, "隐藏或停用，不迁"
		case x.MachineID == nil:
			a.Kind, a.Reason = xbnSkip, "没有落地机登记（蜜罐），先不迁"
		default:
			planDraft(&a, in, want, rate, rerr)
		}
		if len(unmapped) > 0 && a.Kind != xbnSkip {
			a.Diffs = append(a.Diffs, fmt.Sprintf("Xboard 组 %v 不在映射里，没处理", unmapped))
		}
		if a.Kind == xbnDraft {
			if usedNames[normNodeName(a.Name)] {
				a.Kind, a.Reason = xbnSkip, "与另一个要新建的节点重名"
			}
			usedNames[normNodeName(a.Name)] = true
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].XB.Sort < out[j].XB.Sort })
	return out
}

func planUpdate(a *xbNodeAction, want []uuid.UUID, rate decimal.Decimal, rateOK bool) {
	e, x := a.Existing, a.XB
	if e.Sort != x.Sort {
		s := x.Sort
		a.SetSort = &s
		a.Diffs = append(a.Diffs, fmt.Sprintf("排序 %d → %d", e.Sort, x.Sort))
	}
	if rateOK && !e.Rate.Equal(rate) {
		a.SetRate = &rate
		a.Diffs = append(a.Diffs, fmt.Sprintf("倍率 %s → %s", e.Rate.String(), rate.String()))
	}
	if u := unionTags(e.Tags, x.Tags); len(u) != len(e.Tags) {
		a.SetTags = &u
		a.Diffs = append(a.Diffs, fmt.Sprintf("标签 %v → %v", e.Tags, u))
	}
	have := uuidSet(e.PoolIDs)
	for _, id := range want {
		if !have[id] {
			a.AddPools = append(a.AddPools, id)
		}
	}
	if len(a.AddPools) > 0 {
		a.Diffs = append(a.Diffs, fmt.Sprintf("补 %d 个权限组", len(a.AddPools)))
	}
	wantSet := uuidSet(want)
	for _, id := range e.PoolIDs {
		if !wantSet[id] {
			a.Extra = append(a.Extra, id.String())
		}
	}
}

func planDraft(a *xbNodeAction, in xbNodePlanIn, want []uuid.UUID, rate decimal.Decimal, rerr error) {
	x := a.XB
	a.Kind = xbnDraft
	a.Name, a.Country = cleanNodeName(x.Name), flagCountry(x.Name)
	a.PoolIDs, a.Tags, a.Rate = want, x.Tags, rate
	if rerr != nil {
		a.Rate = decimal.NewFromInt(1)
		a.Reason = "倍率读不出，按 1.00 建"
	}
	cfg, why := xbProtocolConfig(x.Type, x.ProtocolSettings)
	if why != "" {
		a.Kind, a.Reason = xbnSkip, why
		return
	}
	a.Config = cfg
	a.ServerName = in.Servers[normNodeName(x.MachineName)]
	host := strings.TrimSpace(x.Host)
	if p, ok := parsePort(x.Port); ok && host != "" && !slices.Contains(in.SkipRelayHosts, strings.ToLower(host)) {
		a.RelayHost, a.RelayPort = host, p
	}
}

// xbProtocolConfig 把 Xboard 的协议配置转成面板存的格式；转不了的返回原因（该节点不建草稿，交人工）。
// 只认两类：vless + REALITY（Xboard tls=2）、shadowsocks（只取加密方式，不带插件）。
// 面板对其余协议要证书路径等节点端才有的信息，不能凭 Xboard 的配置原样搬。
func xbProtocolConfig(nodeType string, raw json.RawMessage) (json.RawMessage, string) {
	var p map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &p) != nil {
		return nil, "协议配置读不出，需人工建"
	}
	switch nodeType {
	case "vless":
		rs, _ := p["reality_settings"].(map[string]any)
		name, port := asText(rs["server_name"]), asText(rs["server_port"])
		priv, pub, sid := asText(rs["private_key"]), asText(rs["public_key"]), asText(rs["short_id"])
		if asText(p["tls"]) != "2" || name == "" || priv == "" || pub == "" {
			return nil, "vless 不是 REALITY，需人工建"
		}
		if port == "" {
			port = "443"
		}
		out := map[string]any{
			"security": "reality", "flow": asText(p["flow"]), "network": "tcp",
			"reality_settings": map[string]any{"server_name": name, "dest": name + ":" + port, "private_key": priv, "public_key": pub, "short_id": sid},
		}
		if n := asText(p["network"]); n != "" && n != "tcp" {
			return nil, "vless 传输层不是 tcp，需人工建"
		}
		b, _ := json.Marshal(out)
		return b, ""
	case "shadowsocks":
		cipher := asText(p["cipher"])
		if cipher == "" || asText(p["plugin"]) != "" {
			return nil, "shadowsocks 带插件或没有加密方式，需人工建"
		}
		b, _ := json.Marshal(map[string]any{"cipher": cipher})
		return b, ""
	}
	return nil, nodeType + " 的协议配置需人工建"
}

// asText 把 JSON 里的字符串或数字读成文本，其余（含 nil）为空串。
func asText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}
