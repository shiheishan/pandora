package service

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/crypto"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 链式组选路由组（00180）：开关打开时，入口文档最前面是路由组规则的副本（原条件 + chain_code=全部成员编号），
// 出站改名 cr-<原名> 接在末尾，其后才是 chain_code 兜底；关掉或删掉路由组即回原链式。
// 注入后过不了能力门（这里用出站组、服务器没报 outbound_group_v1）时不注入、照旧原链式，并在组上给出原因。
func TestChainRouteGroupPG(t *testing.T) {
	e, ctx := newInvEnv(t)
	cdClearGlobal(t, ctx, e)
	keys, err := crypto.NewKeys(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x03}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	e.svc.UsePSKDeriver(keys)

	srvL := e.readyServer(t, ctx, "落地机")
	e.enroll(t, ctx, srvL.ID)
	srvE := e.readyServer(t, ctx, "入口机")
	e.enroll(t, ctx, srvE.ID)
	entry := e.ssNode(t, ctx, srvE.ID, "入口", 21000)
	if _, err := e.svc.ActivateNode(ctx, entry.ID, entry.RowVersion); err != nil {
		t.Fatal(err)
	}
	l1 := e.ssNode(t, ctx, srvL.ID, "落地1", 21001)
	l2 := e.ssNode(t, ctx, srvL.ID, "落地2", 21002)
	var gid uuid.UUID
	if err := e.row(ctx, `INSERT INTO chain_groups (name, entry_node_id) VALUES (?, ?) RETURNING id`, e.name("组"), entry.ID).Scan(&gid); err != nil {
		t.Fatal(err)
	}
	m1, err := e.svc.AddChainMember(ctx, gid, ChainMemberInput{LandingNodeID: l1.ID})
	if err != nil {
		t.Fatal(err)
	}
	m2, err := e.svc.AddChainMember(ctx, gid, ChainMemberInput{LandingNodeID: l2.ID})
	if err != nil {
		t.Fatal(err)
	}

	rg, err := e.svc.CreateRouteGroup(ctx, RouteGroupCreate{Name: e.name("解锁")})
	if err != nil {
		t.Fatal(err)
	}
	setRouting := func(in RoutingInput) {
		t.Helper()
		w, err := e.svc.SetGroupRouting(ctx, rg.ID, rg.RowVersion, in)
		if err != nil {
			t.Fatal(err)
		}
		rg.RowVersion = w.RowVersion
	}
	ssOut := RoutingOutbound{Tag: "nf", Type: "shadowsocks", Settings: json.RawMessage(`{"server":"unlock.example.net","server_port":8388,"method":"chacha20-ietf-poly1305","password":"x"}`)}
	setRouting(RoutingInput{
		Outbounds: []RoutingOutbound{ssOut},
		Routes: []RoutingRule{
			{Priority: 10, Matcher: json.RawMessage(`{"domain_suffix":["netflix.com"]}`), OutboundTag: "nf", Enabled: true},
			{Priority: 20, Matcher: json.RawMessage(`{"domain_suffix":["ads.example.com"]}`), OutboundTag: "block", Enabled: true},
			{Priority: 30, Matcher: json.RawMessage(`{"domain_suffix":["off.example.com"]}`), OutboundTag: "nf", Enabled: false},
		},
	})

	docOf := func() map[string]any {
		t.Helper()
		m, err := e.svc.ServerConfigs(ctx, []uuid.UUID{srvE.ID})
		if err != nil {
			t.Fatal(err)
		}
		d := cdFindDoc(m[srvE.ID], entry.ID)
		if d.JSON == nil {
			t.Fatal("入口节点没有配置文档")
		}
		var body map[string]any
		if err := json.Unmarshal(d.JSON, &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	tags := func(body map[string]any) []string {
		var out []string
		for _, o := range body["outbounds"].([]any) {
			out = append(out, o.(map[string]any)["tag"].(string))
		}
		return out
	}
	plain := docOf()
	plainJSON, _ := json.Marshal(plain)
	if len(plain["routes"].([]any)) != 2 || strings.Contains(string(plainJSON), "cr-") {
		t.Fatalf("没开路由时只有链式兜底：%s", plainJSON)
	}

	patch := func(p ChainGroupPatch) (ChainGroup, error) {
		t.Helper()
		cur, err := e.svc.GetChainGroup(ctx, gid)
		if err != nil {
			t.Fatal(err)
		}
		p.RowVersion = cur.RowVersion
		return e.svc.PatchChainGroup(ctx, gid, p)
	}
	on, off := true, false

	// 开关打开却没选组：422
	if _, err := patch(ChainGroupPatch{RouteEnabled: &on}); !isValidation(err) {
		t.Fatalf("没选组就打开应 422：%v", err)
	}
	// 选了不存在的组：422
	ghost := uuid.New()
	if _, err := patch(ChainGroupPatch{RouteGroup: OptionalUUID{Set: true, Value: &ghost}}); !isValidation(err) {
		t.Fatalf("不存在的组应 422：%v", err)
	}
	// 只选组、不开：文档不变
	if _, err := patch(ChainGroupPatch{RouteGroup: OptionalUUID{Set: true, Value: &rg.ID}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(docOf()); !bytes.Equal(got, plainJSON) {
		t.Fatalf("只选组不开不该改文档：%s", got)
	}

	// 打开：两条启用规则复制在最前（顺序同路由组），带全部成员编号；出站 cr-nf 接在链式出站后面
	g, err := patch(ChainGroupPatch{RouteEnabled: &on})
	if err != nil {
		t.Fatal(err)
	}
	if !g.RouteEnabled || g.RouteGroupID == nil || *g.RouteGroupID != rg.ID || g.RouteNote != "" {
		t.Fatalf("组上应显示已开且无原因：%+v", g)
	}
	body := docOf()
	routes := body["routes"].([]any)
	if len(routes) != 4 {
		t.Fatalf("应为 2 条路由组规则 + 2 条链式兜底：%v", routes)
	}
	wantCodes := []any{float64(m1.Code), float64(m2.Code)}
	for i, want := range []struct{ out, suffix string }{{"cr-nf", "netflix.com"}, {"block", "ads.example.com"}} {
		r := routes[i].(map[string]any)
		mt := r["matcher"].(map[string]any)
		codes, _ := json.Marshal(mt["chain_code"])
		wc, _ := json.Marshal(wantCodes)
		if r["outbound"] != want.out || mt["domain_suffix"].([]any)[0] != want.suffix || !bytes.Equal(codes, wc) {
			t.Fatalf("第 %d 条规则不对：%v", i, r)
		}
	}
	for i, m := range []ChainMember{m1, m2} {
		r := routes[2+i].(map[string]any)
		if r["matcher"].(map[string]any)["chain_code"] != float64(m.Code) {
			t.Fatalf("链式兜底应排在路由组规则后面：%v", routes)
		}
	}
	if got := tags(body); len(got) != 3 || got[2] != "cr-nf" {
		t.Fatalf("出站应为两个链式 + cr-nf：%v", got)
	}

	// 路由组规则用了应用层协议条件；服务器没报 sniff_v1：不注入、回原链式，组上给原因
	setRouting(RoutingInput{
		Outbounds: []RoutingOutbound{ssOut},
		Routes:    []RoutingRule{{Priority: 10, Matcher: json.RawMessage(`{"app_protocol":["quic"]}`), OutboundTag: "nf", Enabled: true}},
	})
	if got, _ := json.Marshal(docOf()); !bytes.Equal(got, plainJSON) {
		t.Fatalf("能力门不过应回原链式：%s", got)
	}
	g, err = e.svc.GetChainGroup(ctx, gid)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(g.RouteNote, chainRouteNotePrefix) || !strings.Contains(g.RouteNote, "应用层协议") {
		t.Fatalf("组上应写明没生效的原因：%q", g.RouteNote)
	}
	// 服务器报了 sniff_v1：注入
	m := NewSessionManager(newFakeBackend(), nil, fastOptions())
	e.svc.UseSessions(m)
	if err := e.svc.repo.EnsureMainInstance(ctx, srvE.ID, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	sess, err := m.OpenInstanceVerified(ctx, srvE.ID, srvE.ID, Hello{Features: []string{FeatureSniff}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sess.Close(ErrSessionPeerGone) })
	body = docOf()
	if r := body["routes"].([]any)[0].(map[string]any); r["outbound"] != "cr-nf" {
		t.Fatalf("支持嗅探后应注入：%v", r)
	}
	if g, _ = e.svc.GetChainGroup(ctx, gid); g.RouteNote != "" {
		t.Fatalf("生效后不该有原因：%q", g.RouteNote)
	}

	// 关掉开关：回原链式
	if _, err := patch(ChainGroupPatch{RouteEnabled: &off}); err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(docOf()); !bytes.Equal(got, plainJSON) {
		t.Fatalf("关掉应回原链式：%s", got)
	}

	// 再打开后删掉路由组：引用置空，回原链式
	if _, err := patch(ChainGroupPatch{RouteEnabled: &on}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.DeleteRouteGroup(ctx, rg.ID, rg.RowVersion); err != nil {
		t.Fatal(err)
	}
	g, err = e.svc.GetChainGroup(ctx, gid)
	if err != nil {
		t.Fatal(err)
	}
	if g.RouteGroupID != nil {
		t.Fatalf("删组后引用应置空：%+v", g)
	}
	if got, _ := json.Marshal(docOf()); !bytes.Equal(got, plainJSON) {
		t.Fatalf("删组后应回原链式：%s", got)
	}
}

func isValidation(err error) bool {
	var e *errs.Error
	return errors.As(err, &e) && e.Code == errs.ValidationFailed
}
