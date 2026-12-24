package service

// 站内行为事件的落库与清理（真库）：约束是否收得下清单里的每个值、匿名与登录两种行、保留期按时间分批删。

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/behavior/repo"
	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/aegispanel/aegis/internal/pkg/reqmeta"
	"github.com/aegispanel/aegis/internal/pkg/testkit"
	"github.com/aegispanel/aegis/internal/pkg/tx"
)

// pgEnv 是连真库的环境：事务挂在 ctx 上，用例结束回滚；总开关用替身（开着），时钟固定。
type pgEnv struct {
	svc  *Service
	ctx  context.Context
	row  func(q string, args ...any) *sql.Row
	rows func(q string, args ...any) (*sql.Rows, error)
	exec func(q string, args ...any) error
}

func newPGEnv(t *testing.T, now time.Time) *pgEnv {
	t.Helper()
	d := testkit.DB(t)
	ctx := testkit.TxCtx(t, d)
	return &pgEnv{
		svc:  &Service{repo: repo.New(d), tx: tx.NewManager(d), switches: &fakeSwitches{on: true}, users: &fakeUsers{}, now: func() time.Time { return now }},
		ctx:  ctx,
		row:  func(q string, args ...any) *sql.Row { return d.Conn(ctx).Raw(q, args...).Row() },
		rows: func(q string, args ...any) (*sql.Rows, error) { return d.Conn(ctx).Raw(q, args...).Rows() },
		exec: func(q string, args ...any) error { return d.Conn(ctx).Exec(q, args...).Error },
	}
}

func (e *pgEnv) mkUser(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.row(`INSERT INTO users (email) VALUES (?) RETURNING id`, "behavior-"+uuid.NewString()[:8]+"@example.test").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

type storedEvent struct {
	At      time.Time
	UserID  *uuid.UUID
	Kind    string
	Code    *string
	PlanID  *uuid.UUID
	SubID   *uuid.UUID
	OrderID *uuid.UUID
	Value   *int
	Device  string
}

func (e *pgEnv) eventsOf(t *testing.T, visitor uuid.UUID) []storedEvent {
	t.Helper()
	rows, err := e.rows(`SELECT at, user_id, kind, code, plan_id, subscription_id, order_id, value, device
		FROM behavior_events WHERE visitor_id = ? ORDER BY at, id`, visitor)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []storedEvent
	for rows.Next() {
		var ev storedEvent
		if err := rows.Scan(&ev.At, &ev.UserID, &ev.Kind, &ev.Code, &ev.PlanID, &ev.SubID, &ev.OrderID, &ev.Value, &ev.Device); err != nil {
			t.Fatal(err)
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRecordPG(t *testing.T) {
	now := time.Date(2027, 1, 1, 2, 30, 0, 0, time.UTC)
	e := newPGEnv(t, now)
	s, user, visitor := e.svc, e.mkUser(t), uuid.New()
	browser := reqmeta.With(e.ctx, reqmeta.Meta{UserAgent: chromeUA})

	// 没登录时的落地与首页
	out, err := s.Record(browser, Batch{Visitor: visitor.String(), Events: []Incoming{
		{Kind: KindLanding, Code: "m-recall-0101", Value: intp(1), AgoMs: 60_000},
		{Kind: KindPageView, Code: "home", AgoMs: 59_000},
	}})
	if err != nil || out != (Outcome{Recording: true, Accepted: 2}) {
		t.Fatalf("匿名上报：%+v %v", out, err)
	}
	// 登录后进续费确认页、付款页
	out, err = s.Record(authn.With(browser, authn.Principal{UserID: user}), Batch{Visitor: visitor.String(), Events: []Incoming{
		{Kind: KindPageView, Code: "checkout.change", Subscription: testSub, Plan: testPlan, AgoMs: 3_000},
		{Kind: KindPageView, Code: "checkout.pay", Order: testOrder},
	}})
	if err != nil || out != (Outcome{Recording: true, Accepted: 2}) {
		t.Fatalf("登录后上报：%+v %v", out, err)
	}

	got := e.eventsOf(t, visitor)
	if len(got) != 4 {
		t.Fatalf("应有 4 行，实际 %d：%+v", len(got), got)
	}
	landing, home, change, pay := got[0], got[1], got[2], got[3]
	if landing.Kind != KindLanding || strOf(landing.Code) != "m-recall-0101" || landing.Value == nil || *landing.Value != 1 ||
		landing.UserID != nil || !landing.At.Equal(now.Add(-time.Minute)) || landing.Device != "windows.chrome" {
		t.Errorf("落地行不对：%+v", landing)
	}
	if home.Kind != KindPageView || strOf(home.Code) != "home" || home.UserID != nil || home.Value != nil || home.SubID != nil {
		t.Errorf("首页行不对：%+v", home)
	}
	if change.UserID == nil || *change.UserID != user || strOf(change.Code) != "checkout.change" || idOf(change.SubID) != testSub ||
		idOf(change.PlanID) != testPlan || change.OrderID != nil || !change.At.Equal(now.Add(-3*time.Second)) {
		t.Errorf("换套餐确认页的行不对：%+v", change)
	}
	if pay.UserID == nil || *pay.UserID != user || idOf(pay.OrderID) != testOrder || pay.SubID != nil || !pay.At.Equal(now) {
		t.Errorf("付款页的行不对：%+v", pay)
	}

	// 写入预算数的写入量：起点之后的全部行，与其中没登录的；起点那一刻的算在内
	r := repo.New(testkit.DB(t))
	if all, anon, err := r.Written(e.ctx, now.Add(-24*time.Hour)); err != nil || all != 4 || anon != 2 {
		t.Errorf("过去 24 小时应是 4 行、其中匿名 2 行：%d %d %v", all, anon, err)
	}
	if all, anon, err := r.Written(e.ctx, now.Add(-59*time.Second)); err != nil || all != 3 || anon != 1 {
		t.Errorf("59 秒内应是 3 行（首页、换套餐页、付款页）、其中匿名 1 行：%d %d %v", all, anon, err)
	}
}

// 清单里的每个页面代号、各种设备类别都过得了库里的 CHECK：过不了的话整批落库失败。
func TestRecordFitsConstraintsPG(t *testing.T) {
	e := newPGEnv(t, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	s, user, visitor := e.svc, e.mkUser(t), uuid.New()

	for _, ua := range []string{
		"", // none
		"curl/8.5.0",
		"SomethingNew/1.0", // other.other
		"Mozilla/5.0 (Linux; Android 12; HarmonyOS; NOH-AN00) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/114.0.0.0 Mobile Safari/537.36 DingTalk(7.6.0)",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 QQ/9.0.60.620",
	} {
		c := authn.With(reqmeta.With(e.ctx, reqmeta.Meta{UserAgent: ua}), authn.Principal{UserID: user})
		events := append(views(Pages...), Incoming{Kind: KindLanding, Code: "a.b_c-d", Value: intp(1)}, Incoming{Kind: KindLanding})
		out, err := s.Record(c, Batch{Visitor: visitor.String(), Events: events})
		if err != nil {
			t.Fatalf("UA %q：%v", ua, err)
		}
		if out.Accepted != len(Pages)+2 {
			t.Fatalf("UA %q：应收下 %d 个，实际 %d", ua, len(Pages)+2, out.Accepted)
		}
	}
	var devices string
	if err := e.row(`SELECT string_agg(DISTINCT device, ' ' ORDER BY device) FROM behavior_events WHERE visitor_id = ?`, visitor).Scan(&devices); err != nil {
		t.Fatal(err)
	}
	if want := "bot harmonyos.dingtalk ios.qq-app none other.other"; devices != want {
		t.Fatalf("设备类别 %q want %q", devices, want)
	}
}

// 保留期清理：只删截止时间之前的，一次最多删 batch 行，先删最早的。
func TestPurgePG(t *testing.T) {
	now := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	e := newPGEnv(t, now)
	s, ctx, visitor := e.svc, e.ctx, uuid.New()
	browser := reqmeta.With(ctx, reqmeta.Meta{UserAgent: chromeUA})

	// 上报的间隔最多算一小时，造旧数据直接改时刻
	if _, err := s.Record(browser, Batch{Visitor: visitor.String(), Events: views("home", "login", "register", "login", "home")}); err != nil {
		t.Fatal(err)
	}
	ages := []int{100, 95, 91, 90, 1} // 各行距今多少天
	for i, days := range ages {
		if err := e.exec(`UPDATE behavior_events SET at = ? WHERE id = (
			SELECT id FROM behavior_events WHERE visitor_id = ? ORDER BY id OFFSET ? LIMIT 1)`, now.AddDate(0, 0, -days), visitor, i); err != nil {
			t.Fatal(err)
		}
	}
	left := func() []int {
		var out []int
		for _, ev := range e.eventsOf(t, visitor) {
			out = append(out, int(now.Sub(ev.At).Hours()/24))
		}
		return out
	}
	before := now.AddDate(0, 0, -90)

	n, err := s.Purge(ctx, before, 2)
	if err != nil || n != 2 {
		t.Fatalf("第一批应删 2 行：%d %v", n, err)
	}
	if got := left(); len(got) != 3 || got[0] != 91 {
		t.Fatalf("应先删最早的两行，剩下 %v", got)
	}
	n, err = s.Purge(ctx, before, 2)
	if err != nil || n != 1 {
		t.Fatalf("第二批应删 1 行：%d %v", n, err)
	}
	// 正好在截止时间上的（90 天整）不删：删的是更早的
	if got := left(); len(got) != 2 || got[0] != 90 || got[1] != 1 {
		t.Fatalf("应剩 90 天与 1 天的两行，实际 %v", got)
	}
	if n, err := s.Purge(ctx, before, 2); err != nil || n != 0 {
		t.Fatalf("没有更早的了：%d %v", n, err)
	}
}
