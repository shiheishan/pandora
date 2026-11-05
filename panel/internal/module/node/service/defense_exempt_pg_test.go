package service

// 误判回放（defense_replay.go）与基础设施豁免（defense_exempt.go）的 PostgreSQL 集成测试。

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/node/repo"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/ipintel"
)

func exFields(t *testing.T, err error) map[string]string {
	t.Helper()
	e := errs.As(err)
	if e == nil || e.Code != errs.ValidationFailed {
		t.Fatalf("应是 422，得 %v", err)
	}
	return e.Fields
}

// 新增：规整前缀、记操作人、写审计；重复、过宽、备注过长、到期时间不合法都 422。
func TestCreateExemptionValidationAndAuditPG(t *testing.T) {
	svc, e, ctx, admin := newDefenseSettingsEnv(t)
	exp := svc.now().Add(48 * time.Hour)
	got, err := svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "203.0.113.77/24", Note: " 自家中转 ", ExpiresAt: &exp})
	if err != nil {
		t.Fatal(err)
	}
	if got.Prefix.String() != "203.0.113.0/24" || got.Note != "自家中转" || !got.Active || got.ExpiresAt == nil {
		t.Fatalf("结果不对：%+v", got)
	}
	var n int64
	if err := e.row(ctx, `SELECT count(*) FROM audit_events WHERE action = ? AND actor_id = ? AND resource_id = ?`,
		ActionDefenseExemptionCreate, admin, got.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("应写 1 条审计：%d %v", n, err)
	}
	var by *uuid.UUID
	if err := e.row(ctx, `SELECT created_by FROM node_defense_exemptions WHERE id = ?`, got.ID).Scan(&by); err != nil || by == nil || *by != admin {
		t.Fatalf("应记操作人：%v %v", by, err)
	}
	// 新增的审计带原因（审计列表的「原因」列读 reason 键）
	var createData string
	if err := e.row(ctx, `SELECT data::text FROM audit_events WHERE action = ? AND resource_id = ?`, ActionDefenseExemptionCreate, got.ID).Scan(&createData); err != nil ||
		!strings.Contains(createData, `"reason": "自家中转"`) {
		t.Fatalf("新增审计要带原因：%s %v", createData, err)
	}

	if _, err := svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "203.0.113.0/24", Note: "验必填"}); exFields(t, err)["prefix"] == "" {
		t.Fatal("重复网段应 422 并指向 prefix")
	}
	if f := exFields(t, errOf(svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "10.0.0.0/8", Note: "验必填"}))); f["prefix"] == "" {
		t.Fatal("过宽 / 私网应 422")
	}
	if f := exFields(t, errOf(svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "198.51.100.1", Note: strings.Repeat("字", 201)}))); f["note"] == "" {
		t.Fatal("备注过长应 422")
	}
	// 备注必填：不写、只写空白都 422，且不落库
	for _, blank := range []string{"", "   ", "\n\t"} {
		if f := exFields(t, errOf(svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "198.51.100.2", Note: blank}))); !strings.Contains(f["note"], "必填") {
			t.Fatalf("备注必填（%q）：%v", blank, f)
		}
	}
	past := svc.now().Add(-time.Minute)
	far := svc.now().Add(DefenseExemptionMaxLife + time.Hour)
	for _, bad := range []*time.Time{&past, &far} {
		if f := exFields(t, errOf(svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "198.51.100.1", Note: "验必填", ExpiresAt: bad}))); f["expires_at"] == "" {
			t.Fatalf("到期时间 %v 应 422", bad)
		}
	}
	// 同时报多项错
	f := exFields(t, errOf(svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "x", Note: strings.Repeat("a", 201)})))
	if f["prefix"] == "" || f["note"] == "" {
		t.Fatalf("应同时报 prefix 与 note：%v", f)
	}
	if n := e.count(t, ctx, `SELECT count(*) FROM node_defense_exemptions`); n != 1 {
		t.Fatalf("失败的请求不该落库：%d 行", n)
	}
}

func errOf[T any](_ T, err error) error { return err }

// 条数上限：满了再加冲突，已到期的不占名额。
func TestCreateExemptionLimitPG(t *testing.T) {
	svc, e, ctx, _ := newDefenseSettingsEnv(t)
	e.mustExec(t, ctx, `
		INSERT INTO node_defense_exemptions (id, prefix, note, created_at, expires_at)
		SELECT gen_random_uuid(), ('100.64.' || (i / 250) || '.' || (i % 250 + 1) || '/32')::cidr, '', now(), NULL
		FROM generate_series(0, ?) AS i`, DefenseExemptionMax-1)
	_, err := svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "198.51.100.1", Note: "验必填"})
	if ae := errs.As(err); ae == nil || ae.Code != errs.Conflict {
		t.Fatalf("满额应 409：%v", err)
	}
	// 让一条到期：名额空出来
	e.mustExec(t, ctx, `UPDATE node_defense_exemptions SET expires_at = ? WHERE prefix = '100.64.0.1/32'`, svc.now().Add(-time.Hour))
	if _, err := svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "198.51.100.1", Note: "验必填"}); err != nil {
		t.Fatalf("已到期的不占名额：%v", err)
	}
}

func TestDeleteExemptionPG(t *testing.T) {
	svc, e, ctx, admin := newDefenseSettingsEnv(t)
	got, err := svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "198.51.100.0/24", Note: "探针"})
	if err != nil {
		t.Fatal(err)
	}
	// 删也要写原因：空白 422，且豁免还在
	if f := exFields(t, svc.DeleteExemption(ctx, got.ID, "  ")); !strings.Contains(f["note"], "必填") {
		t.Fatalf("删豁免不写原因应 422：%v", f)
	}
	if n := e.count(t, ctx, `SELECT count(*) FROM node_defense_exemptions`); n != 1 {
		t.Fatalf("校验失败不该删：%d 行", n)
	}
	if err := svc.DeleteExemption(ctx, got.ID, "验完撤掉"); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, ctx, `SELECT count(*) FROM node_defense_exemptions`); n != 0 {
		t.Fatalf("应已删除：%d", n)
	}
	var data string
	if err := e.row(ctx, `SELECT data::text FROM audit_events WHERE action = ? AND actor_id = ?`, ActionDefenseExemptionDelete, admin).Scan(&data); err != nil ||
		!strings.Contains(data, "198.51.100.0/24") || !strings.Contains(data, "探针") || !strings.Contains(data, `"reason": "验完撤掉"`) {
		t.Fatalf("删除审计应带网段、当初的备注与这次的原因：%s %v", data, err)
	}
	if ae := errs.As(svc.DeleteExemption(ctx, got.ID, "验完撤掉")); ae == nil || ae.Code != errs.NotFound {
		t.Fatalf("再删应 404：%v", ae)
	}
	if ae := errs.As(svc.DeleteExemption(ctx, uuid.New(), "验完撤掉")); ae == nil || ae.Code != errs.NotFound {
		t.Fatalf("不存在应 404：%v", ae)
	}
}

// 库里 CHECK：绕过 service 直接写太宽的网段也写不进去。
func TestExemptionWidthCheckInDBPG(t *testing.T) {
	_, e, ctx, _ := newDefenseSettingsEnv(t)
	for _, p := range []string{"0.0.0.0/0", "10.0.0.0/8", "203.0.0.0/15", "::/0", "2001:db8::/47"} {
		if err := e.exec(ctx, `SAVEPOINT s`); err != nil {
			t.Fatal(err)
		}
		err := e.exec(ctx, `INSERT INTO node_defense_exemptions (id, prefix, note, created_at) VALUES (gen_random_uuid(), ?::cidr, '', now())`, p)
		if err == nil {
			t.Errorf("库应拒绝 %s", p)
		}
		_ = e.exec(ctx, `ROLLBACK TO SAVEPOINT s`)
	}
}

func seedAuth(t *testing.T, svc *Service, ctx context.Context, src, kind, conf string, domestic bool, at time.Time) {
	t.Helper()
	if err := svc.repo.UpsertAuthSource(ctx, repo.AuthSourceRow{Source: src, Kind: kind, Confidence: conf, Domestic: domestic, ASN: 64500, ASName: "TEST-NET", Country: "CN"}, at); err != nil {
		t.Fatal(err)
	}
}

// 规则编译的必经一步：与自家服务器、有效的人工豁免、最近 7 天认证成功过的机房来源重叠的候选前缀整条剔掉；
// 已到期的人工豁免、超过 7 天的自学习、非机房类来源不挡。
func TestFilterDenyPrefixesPG(t *testing.T) {
	svc, e, ctx, _ := newDefenseSettingsEnv(t)
	now := svc.now()
	srv := seedTrafficServer(t, ctx, e)
	e.mustExec(t, ctx, `UPDATE servers SET public_ipv4 = '198.51.100.7', public_ipv6 = '2001:db8:aaaa:1::7' WHERE id = ?`, srv)
	if _, err := svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "203.0.113.0/24", Note: "验必填"}); err != nil {
		t.Fatal(err)
	}
	e.mustExec(t, ctx, `INSERT INTO node_defense_exemptions (id, prefix, note, created_at, expires_at) VALUES (gen_random_uuid(), '192.0.2.0/24', '', ?, ?)`,
		now.Add(-48*time.Hour), now.Add(-time.Hour)) // 已到期
	seedAuth(t, svc, ctx, "100.64.1.1", "datacenter", "high", true, now.Add(-24*time.Hour))   // 近 7 天
	seedAuth(t, svc, ctx, "100.64.2.2", "datacenter", "high", true, now.Add(-8*24*time.Hour)) // 超过 7 天
	seedAuth(t, svc, ctx, "100.64.3.3", "scanner", "high", true, now.Add(-time.Hour))         // 扫描器不自动豁免

	pfx := netip.MustParsePrefix
	cands := []netip.Prefix{
		pfx("198.51.100.7/32"),      // 自家服务器
		pfx("198.51.100.0/24"),      // 包含自家服务器：整条剔掉
		pfx("2001:db8:aaaa:1::/64"), // 自家 v6 的 /64
		pfx("203.0.113.55/32"),      // 在人工段内
		pfx("203.0.0.0/16"),         // 包含人工段
		pfx("192.0.2.9/32"),         // 人工豁免已到期
		pfx("100.64.1.1/32"),        // 自学习，有效
		pfx("100.64.1.0/28"),        // 包含自学习的来源
		pfx("100.64.2.2/32"),        // 自学习，过期
		pfx("100.64.3.3/32"),        // 扫描器
		pfx("100.65.0.0/16"),        // 无关
	}
	kept, dropped, err := svc.FilterDenyPrefixes(ctx, cands)
	if err != nil {
		t.Fatal(err)
	}
	wantKept := map[string]bool{"192.0.2.9/32": true, "100.64.2.2/32": true, "100.64.3.3/32": true, "100.65.0.0/16": true}
	if len(kept) != len(wantKept) {
		t.Fatalf("保留 %v，丢弃 %v", kept, dropped)
	}
	for _, k := range kept {
		if !wantKept[k.String()] {
			t.Errorf("%s 不该保留", k)
		}
	}
	srcOf := map[string]ExemptionSource{}
	for _, d := range dropped {
		srcOf[d.Prefix.String()] = d.Source
		if d.Reason == "" {
			t.Errorf("%s 丢弃要带原因", d.Prefix)
		}
	}
	for p, want := range map[string]ExemptionSource{
		"198.51.100.7/32": ExemptInfra, "198.51.100.0/24": ExemptInfra, "2001:db8:aaaa:1::/64": ExemptInfra,
		"203.0.113.55/32": ExemptManual, "203.0.0.0/16": ExemptManual, "100.64.1.1/32": ExemptLearned, "100.64.1.0/28": ExemptLearned,
	} {
		if srcOf[p] != want {
			t.Errorf("%s 丢弃来源 %q，应为 %q", p, srcOf[p], want)
		}
	}
	// 性质：保留下来的前缀和任何豁免都不重叠
	set, err := svc.loadExemptions(ctx, now, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range kept {
		if _, _, hit := set.match(k); hit {
			t.Errorf("保留的 %s 与豁免重叠", k)
		}
	}
}

func TestExemptionOverviewPG(t *testing.T) {
	svc, e, ctx, _ := newDefenseSettingsEnv(t)
	srv := seedTrafficServer(t, ctx, e)
	e.mustExec(t, ctx, `UPDATE servers SET public_ipv4 = '198.51.100.7', public_ipv6 = '2001:db8:aaaa:1::7' WHERE id = ?`, srv)
	now := svc.now()
	e.mustExec(t, ctx, `INSERT INTO node_defense_exemptions (id, prefix, note, created_at, expires_at) VALUES (gen_random_uuid(), '192.0.2.0/24', 'old', ?, ?)`,
		now.Add(-48*time.Hour), now.Add(-time.Hour))
	if _, err := svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "203.0.113.0/24", Note: "验必填"}); err != nil {
		t.Fatal(err)
	}
	ov, err := svc.ExemptionOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Manual) != 2 {
		t.Fatalf("人工豁免应含已到期的共 2 条：%+v", ov.Manual)
	}
	active := 0
	for _, m := range ov.Manual {
		if m.Active {
			active++
		}
	}
	if active != 1 {
		t.Fatalf("有效的应是 1 条：%+v", ov.Manual)
	}
	has := map[string]bool{}
	for _, a := range ov.Infra {
		has[a] = true
	}
	if !has["198.51.100.7"] || !has["2001:db8:aaaa:1::/64"] {
		t.Fatalf("自家地址应含 v4 与 v6 /64：%v", ov.Infra)
	}
}

// 回放与门禁：没有观察期不通过；观察期满但还有未登记的国内机房来源不通过；自学习不算登记；登记（或自家服务器）后通过。
func TestDomesticDatacenterGatePG(t *testing.T) {
	svc, e, ctx, _ := newDefenseSettingsEnv(t)
	now := svc.now()

	ok, reasons, err := svc.DomesticDatacenterGate(ctx)
	if err != nil || ok || len(reasons) != 1 || !strings.Contains(reasons[0], "还没开始记录") {
		t.Fatalf("没开始观察不能通过，原因要说清楚没开始：%v %v %v", ok, reasons, err)
	}
	rep, err := svc.DomesticDatacenterReplay(ctx)
	if err != nil || rep.ObservedSince != nil || rep.GateReasons == nil || rep.DomesticSources == nil {
		t.Fatalf("空报告应有空切片而不是 nil：%+v %v", rep, err)
	}

	e.mustExec(t, ctx, `INSERT INTO node_defense_observation (id, started_at) VALUES (true, ?)`, now.AddDate(0, 0, -10))
	if ok, _, _ := svc.DomesticDatacenterGate(ctx); ok {
		t.Fatal("观察 10 天不够")
	}
	e.mustExec(t, ctx, `UPDATE node_defense_observation SET started_at = ?`, now.AddDate(0, 0, -30).Add(-time.Minute))
	if ok, _, _ := svc.DomesticDatacenterGate(ctx); !ok {
		t.Fatal("观察满 30 天且没有来源，应通过")
	}
	e.mustExec(t, ctx, `UPDATE node_defense_observation SET started_at = ?`, now.AddDate(0, 0, -30).Add(time.Minute))
	if ok, _, _ := svc.DomesticDatacenterGate(ctx); ok {
		t.Fatal("差一分钟满 30 天不能通过")
	}
	e.mustExec(t, ctx, `UPDATE node_defense_observation SET started_at = ?`, now.AddDate(0, 0, -40))

	seedAuth(t, svc, ctx, "100.64.1.1", "datacenter", "high", true, now.Add(-time.Hour))
	seedAuth(t, svc, ctx, "100.64.1.2", "datacenter", "medium", true, now.Add(-2*time.Hour))
	seedAuth(t, svc, ctx, "100.64.9.9", "datacenter", "high", false, now.Add(-time.Hour)) // 境外机房
	seedAuth(t, svc, ctx, "100.64.7.7", "scanner", "high", false, now.Add(-time.Hour))    // 境外扫描器：不计
	rep, err = svc.DomesticDatacenterReplay(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rep.GateOK || rep.DomesticTotal != 2 || rep.Uncovered != 2 || rep.HighUncovered != 1 || rep.OverseasDatacenter != 1 || rep.ObservedDays != 40 {
		t.Fatalf("回放读数不对：%+v", rep)
	}
	if rep.DomesticSources[0].Source != "100.64.1.1" || rep.DomesticSources[0].Exemption != ExemptLearned {
		t.Fatalf("高置信度在前，且 7 天内认证过的显示自学习：%+v", rep.DomesticSources[0])
	}

	// 自学习只是运行期保护，不算有人看过：仍然不能通过
	if ok, _, _ := svc.DomesticDatacenterGate(ctx); ok {
		t.Fatal("只有自学习豁免不能通过门禁")
	}
	// 人工登记其中一个：还差一个
	if _, err := svc.CreateExemption(ctx, DefenseExemptionInput{Prefix: "100.64.1.0/30", Note: "验必填"}); err != nil {
		t.Fatal(err)
	}
	// /30 覆盖 .1 与 .2，两个都登记了
	rep, _ = svc.DomesticDatacenterReplay(ctx)
	if !rep.GateOK || rep.Uncovered != 0 || rep.DomesticSources[0].Exemption != ExemptManual {
		t.Fatalf("两个都被人工段覆盖应通过：%+v", rep)
	}
	// 新出现一个未登记的：又不通过；用自家服务器地址覆盖它：通过
	seedAuth(t, svc, ctx, "100.64.5.5", "datacenter", "high", true, now)
	if ok, _, _ := svc.DomesticDatacenterGate(ctx); ok {
		t.Fatal("新来源未登记应不通过")
	}
	srv := seedTrafficServer(t, ctx, e)
	e.mustExec(t, ctx, `UPDATE servers SET public_ipv4 = '100.64.5.5' WHERE id = ?`, srv)
	rep, _ = svc.DomesticDatacenterReplay(ctx)
	if !rep.GateOK {
		t.Fatalf("自家服务器地址算登记：%+v", rep)
	}
	// 人工豁免到期后不再覆盖
	e.mustExec(t, ctx, `UPDATE node_defense_exemptions SET created_at = ?, expires_at = ?`, now.Add(-2*time.Hour), now.Add(-time.Hour))
	if ok, _, _ := svc.DomesticDatacenterGate(ctx); ok {
		t.Fatal("人工豁免到期后应又不通过")
	}
	// 30 天前最后一次出现的来源不进回放
	e.mustExec(t, ctx, `UPDATE node_defense_auth_sources SET last_seen = ?`, now.AddDate(0, 0, -31))
	rep, _ = svc.DomesticDatacenterReplay(ctx)
	if rep.DomesticTotal != 0 {
		t.Fatalf("超过 30 天的来源不进回放：%+v", rep)
	}
}

const recordTSV = "1.2.3.0\t1.2.3.255\t64500\tCN\tALIBABA-CN-NET\n" +
	"5.6.7.0\t5.6.7.255\t64501\tUS\tAMAZON-02\n" +
	"8.8.8.0\t8.8.8.255\t64502\tCN\tCHINANET-BACKBONE\n" +
	"9.9.9.0\t9.9.9.255\t64502\tCN\tCHINANET-BACKBONE\n" +
	"2001:db8::\t2001:db8::ffff\t64503\tCN\tALIBABA-CN-NET\n"

// 在线上报里认证成功的来源：只记机房 / 扫描器类，IPv6 按 /64，同一来源次数累加，运营商宽带不记；
// 观察起点只记第一次；名单外、别的服务器的上报不记。
func TestIngestOnlineRecordsAuthSourcesPG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	f := newTrafficFixture(t, ctx, e)
	src := newIntelSource(t, gzipTSV(recordTSV))
	e.svc.UseIPIntelSource(src.srv.URL, src.srv.Client(), ipintel.Floor{Rows4: 4, Rows6: 1, ASNs: 3}, ipintel.DefaultParseLimits)
	if _, err := e.svc.RefreshIPIntel(ctx); err != nil {
		t.Fatal(err)
	}
	ip := netip.MustParseAddr
	entries := []OnlineEntry{
		{NodeID: f.n1, UID: f.uidA, IPs: []netip.Addr{ip("1.2.3.4"), ip("::ffff:1.2.3.4"), ip("5.6.7.8"), ip("8.8.8.8"), ip("2001:db8::1"), ip("2001:db8::2"), ip("100.100.100.100")}},
		{NodeID: f.n2, UID: f.uidB, IPs: []netip.Addr{ip("1.2.3.99")}}, // 名单外
		{NodeID: f.nx, UID: f.uidA, IPs: []netip.Addr{ip("1.2.3.98")}}, // 别的服务器
	}
	if err := e.svc.IngestOnline(ctx, f.server, entries, f.members); err != nil {
		t.Fatal(err)
	}
	rows, err := e.svc.repo.ListAuthSources(ctx, e.svc.now().AddDate(0, 0, -1))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]repo.AuthSourceRow{}
	for _, r := range rows {
		got[r.Source] = r
	}
	if len(got) != 3 {
		t.Fatalf("应只记 3 个机房类来源（国内 v4、境外 v4、国内 v6 /64）：%+v", rows)
	}
	if r := got["1.2.3.4"]; r.Kind != "datacenter" || !r.Domestic || r.Hits != 1 || r.ASN != 64500 {
		t.Fatalf("国内机房记录不对：%+v", r)
	}
	if r := got["5.6.7.8"]; r.Kind != "datacenter" || r.Domestic {
		t.Fatalf("境外机房记录不对：%+v", r)
	}
	if r := got["2001:db8::"]; r.Kind != "datacenter" || !r.Domestic {
		t.Fatalf("v6 应按 /64 记：%+v", got)
	}
	start, err := e.svc.repo.DefenseObservationStart(ctx)
	if err != nil || start == nil {
		t.Fatalf("应记下观察起点：%v %v", start, err)
	}

	// 再报一次（时钟前移一小时）：次数累加，观察起点不变，最近时间推进
	first := *start
	later := e.svc.now().Add(time.Hour)
	e.svc.now = func() time.Time { return later }
	if err := e.svc.IngestOnline(ctx, f.server, entries[:1], f.members); err != nil {
		t.Fatal(err)
	}
	rows, _ = e.svc.repo.ListAuthSources(ctx, later.AddDate(0, 0, -1))
	for _, r := range rows {
		if r.Source == "1.2.3.4" && (r.Hits != 2 || !r.LastSeen.Equal(later) || r.FirstSeen.Equal(later)) {
			t.Fatalf("累加不对：%+v", r)
		}
	}
	if start2, _ := e.svc.repo.DefenseObservationStart(ctx); start2 == nil || !start2.Equal(first) {
		t.Fatalf("观察起点不该变：%v → %v", first, start2)
	}
	// 不落任何用户 / 订阅信息：表里只有来源与归类这些列
	var cols int64
	if err := e.row(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_name = 'node_defense_auth_sources'`).Scan(&cols); err != nil || cols != 10 {
		t.Fatalf("认证来源表应只有 10 列（不含用户 / 订阅 / 节点）：%d %v", cols, err)
	}
}

// 没装 IP 情报数据时也不能出错：查不到就归 unknown，不记。
func TestIngestOnlineRecordsNothingWithoutIntelPG(t *testing.T) {
	e, ctx := newTrafficEnv(t)
	f := newTrafficFixture(t, ctx, e)
	entries := []OnlineEntry{{NodeID: f.n1, UID: f.uidA, IPs: []netip.Addr{netip.MustParseAddr("1.2.3.4")}}}
	if err := e.svc.IngestOnline(ctx, f.server, entries, f.members); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, ctx, `SELECT count(*) FROM node_defense_auth_sources`); n != 0 {
		t.Fatalf("不该记：%d", n)
	}
	if start, _ := e.svc.repo.DefenseObservationStart(ctx); start == nil {
		t.Fatal("观察起点只看有没有在收认证上报，没有归类数据也应记下")
	}
}

// 保留期：认证来源最近一次出现超过 30 天的删掉。
func TestPurgeAuthSourcesRetentionPG(t *testing.T) {
	svc, _, ctx, _ := newDefenseSettingsEnv(t)
	now := svc.now()
	seedAuth(t, svc, ctx, "100.64.1.1", "datacenter", "high", true, now.AddDate(0, 0, -31))
	seedAuth(t, svc, ctx, "100.64.1.2", "datacenter", "high", true, now.AddDate(0, 0, -29))
	n, err := svc.PurgeRetention(ctx, "node_defense_auth_sources", now, 100)
	if err != nil || n != 1 {
		t.Fatalf("应删 1 行：%d %v", n, err)
	}
	rows, _ := svc.repo.ListAuthSources(ctx, now.AddDate(0, 0, -60))
	if len(rows) != 1 || rows[0].Source != "100.64.1.2" {
		t.Fatalf("剩下的不对：%+v", rows)
	}
}

// 同一来源再次记录：归类以最新为准（数据集更新后会变），首次时间不变，最近时间不倒退。
func TestUpsertAuthSourceRefreshesClassPG(t *testing.T) {
	svc, _, ctx, _ := newDefenseSettingsEnv(t)
	now := svc.now()
	seedAuth(t, svc, ctx, "100.64.1.1", "datacenter", "medium", true, now.Add(-2*time.Hour))
	if err := svc.repo.UpsertAuthSource(ctx, repo.AuthSourceRow{Source: "100.64.1.1", Kind: "scanner", Confidence: "high", Domestic: false, ASN: 64999, ASName: "NEW-NET", Country: "US"}, now.Add(-3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	rows, err := svc.repo.ListAuthSources(ctx, now.Add(-24*time.Hour))
	if err != nil || len(rows) != 1 {
		t.Fatalf("%v %v", rows, err)
	}
	r := rows[0]
	if r.Kind != "scanner" || r.Confidence != "high" || r.Domestic || r.ASN != 64999 || r.ASName != "NEW-NET" || r.Country != "US" || r.Hits != 2 {
		t.Fatalf("归类应以最新为准：%+v", r)
	}
	if !r.LastSeen.Equal(now.Add(-2 * time.Hour)) {
		t.Fatalf("最近时间不该倒退：%v", r.LastSeen)
	}
}

// 填了 DDNS 域名的服务器：自家地址按域名现解析，不信库里记的旧 IP；解析不出来才退回库里的；解析结果会缓存。
func TestInfraAddrsFollowDDNSPG(t *testing.T) {
	svc, e, ctx, _ := newDefenseSettingsEnv(t)
	srv := seedTrafficServer(t, ctx, e)
	e.mustExec(t, ctx, `UPDATE servers SET public_ipv4 = '198.51.100.7', ddns_host = 'home.example.com' WHERE id = ?`, srv)
	calls := 0
	svc.lookupIP = func(_ context.Context, host string) ([]netip.Addr, error) {
		calls++
		if host != "home.example.com" {
			t.Fatalf("解析了不该解析的域名 %s", host)
		}
		return []netip.Addr{netip.MustParseAddr("203.0.113.40")}, nil
	}
	got, err := svc.infraAddrs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	has := map[string]bool{}
	for _, a := range got {
		has[a] = true
	}
	if !has["203.0.113.40"] || has["198.51.100.7"] {
		t.Fatalf("应只用域名解析出的地址，不用库里的旧 IP：%v", got)
	}
	if _, err := svc.infraAddrs(ctx); err != nil || calls != 1 {
		t.Fatalf("第二次应走缓存：calls=%d err=%v", calls, err)
	}

	// 解析失败退回库里记的
	svc.ddns = ddnsCache{}
	svc.lookupIP = func(context.Context, string) ([]netip.Addr, error) { return nil, errors.New("nxdomain") }
	got, err = svc.infraAddrs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	has = map[string]bool{}
	for _, a := range got {
		has[a] = true
	}
	if !has["198.51.100.7"] {
		t.Fatalf("解析失败应退回库里的地址：%v", got)
	}
}
