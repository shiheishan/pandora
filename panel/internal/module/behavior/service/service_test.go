package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/behavior/model"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/reqmeta"
)

const testVisitor = "0193e1a0-0000-7000-8000-0000000000aa"

const chromeUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

type fakeStore struct {
	inserts [][]model.Event
	err     error
	// 过去 24 小时的写入量（全部的、没登录的）与被问了几次、问的起点
	all, anon int64
	counted   []time.Time
}

func (f *fakeStore) Written(_ context.Context, since time.Time) (int64, int64, error) {
	f.counted = append(f.counted, since)
	return f.all, f.anon, nil
}

func (f *fakeStore) Insert(_ context.Context, rows []model.Event) error {
	if f.err != nil {
		return f.err
	}
	f.inserts = append(f.inserts, rows)
	return nil
}

func (f *fakeStore) Purge(context.Context, time.Time, int) (int64, error) { return 0, nil }

type fakeSwitches struct {
	on    bool
	err   error
	asked []string
}

func (f *fakeSwitches) SwitchEnabled(_ context.Context, code string) (bool, error) {
	f.asked = append(f.asked, code)
	return f.on, f.err
}

// fakeTx 直接跑 fn：单测不连库。
type fakeTx struct{}

func (fakeTx) DoAsyncCommit(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

// fakeUsers 记下问过谁，名单里的回已注销。
type fakeUsers struct {
	deleted map[uuid.UUID]bool
	asked   []uuid.UUID
}

func (f *fakeUsers) IsDeleted(_ context.Context, id uuid.UUID) (bool, error) {
	f.asked = append(f.asked, id)
	return f.deleted[id], nil
}

var fixedNow = time.Date(2027, 1, 1, 2, 30, 0, 123456789, time.UTC)

func newTestService(on bool) (*Service, *fakeStore, *fakeSwitches) {
	st, sw := &fakeStore{}, &fakeSwitches{on: on}
	return &Service{repo: st, tx: fakeTx{}, switches: sw, users: &fakeUsers{}, now: func() time.Time { return fixedNow }}, st, sw
}

func codeOf(err error) errs.Code {
	if e := errs.As(err); e != nil {
		return e.Code
	}
	return ""
}

func browserCtx() context.Context {
	return reqmeta.With(context.Background(), reqmeta.Meta{UserAgent: chromeUA})
}

func views(codes ...string) []Incoming {
	out := make([]Incoming, len(codes))
	for i, c := range codes {
		out[i] = Incoming{Kind: KindPageView, Code: c}
	}
	return out
}

func TestRecordSignedIn(t *testing.T) {
	s, st, sw := newTestService(true)
	user := uuid.New()
	ctx := authn.With(browserCtx(), authn.Principal{UserID: user})

	out, err := s.Record(ctx, Batch{Visitor: testVisitor, Events: []Incoming{
		{Kind: KindLanding, Code: "m-recall-0101", AgoMs: 12_000},
		{Kind: KindPageView, Code: "checkout.renew", Subscription: testSub, AgoMs: 2_000},
		{Kind: "click", Code: "subs"}, // 清单外的丢掉，其余照记
		{Kind: KindPageView, Code: "subs"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if out != (Outcome{Recording: true, Accepted: 3}) {
		t.Fatalf("结果 %+v", out)
	}
	if len(sw.asked) != 1 || sw.asked[0] != settingssvc.SwitchBehaviorTracking {
		t.Fatalf("应只问总开关 %s，实际 %v", settingssvc.SwitchBehaviorTracking, sw.asked)
	}
	if len(st.inserts) != 1 || len(st.inserts[0]) != 3 {
		t.Fatalf("应一次落 3 行：%+v", st.inserts)
	}
	rows := st.inserts[0]
	// 时刻 = 服务端的钟（截到微秒，库里存得下的精度）减去浏览器报的间隔
	base := fixedNow.Truncate(time.Microsecond)
	for i, want := range []time.Time{base.Add(-12 * time.Second), base.Add(-2 * time.Second), base} {
		if !rows[i].At.Equal(want) {
			t.Errorf("第 %d 行时刻 %v want %v", i, rows[i].At, want)
		}
	}
	for i, r := range rows {
		if r.VisitorID.String() != testVisitor || r.UserID == nil || *r.UserID != user || r.Device != "windows.chrome" {
			t.Errorf("第 %d 行访客、账号或设备不对：%+v", i, r)
		}
	}
	if rows[0].Kind != KindLanding || strOf(rows[0].Code) != "m-recall-0101" || idOf(rows[1].SubscriptionID) != testSub || strOf(rows[2].Code) != "subs" {
		t.Errorf("行内容不对：%+v", rows)
	}
}

// 没登录的一次上报只记前几个：不要账号就能发，不能让它往表里灌。
func TestRecordAnonymousIsCapped(t *testing.T) {
	s, st, _ := newTestService(true)
	batch := Batch{Visitor: testVisitor, Events: append([]Incoming{{Kind: "junk"}}, views("home", "login", "register", "login", "home", "login", "register")...)}

	out, err := s.Record(browserCtx(), batch)
	if err != nil {
		t.Fatal(err)
	}
	if out != (Outcome{Recording: true, Accepted: MaxAnonymousEvents}) {
		t.Fatalf("结果 %+v", out)
	}
	rows := st.inserts[0]
	if len(rows) != MaxAnonymousEvents {
		t.Fatalf("落了 %d 行，上限 %d", len(rows), MaxAnonymousEvents)
	}
	// 清单外的不占名额：记下的是前 5 个合规的
	for i, want := range []string{"home", "login", "register", "login", "home"} {
		if strOf(rows[i].Code) != want || rows[i].UserID != nil {
			t.Errorf("第 %d 行 code=%s user=%v，应是匿名的 %s", i, strOf(rows[i].Code), rows[i].UserID, want)
		}
	}

	// 登录着的不受这个上限
	s2, st2, _ := newTestService(true)
	ctx := authn.With(browserCtx(), authn.Principal{UserID: uuid.New()})
	if out, err := s2.Record(ctx, batch); err != nil || out.Accepted != 7 || len(st2.inserts[0]) != 7 {
		t.Fatalf("登录着应全记：%+v %v", out, err)
	}
}

// 总开关关着：什么都不记，照样回成功，Recording 为假让浏览器这次访问不再报。
func TestRecordSwitchOff(t *testing.T) {
	s, st, _ := newTestService(false)
	out, err := s.Record(authn.With(browserCtx(), authn.Principal{UserID: uuid.New()}), Batch{Visitor: testVisitor, Events: views("subs")})
	if err != nil {
		t.Fatal(err)
	}
	if out != (Outcome{}) || len(st.inserts) != 0 {
		t.Fatalf("关着不该落库：%+v %+v", out, st.inserts)
	}
}

// 我们自己的运维请求不是用户的行为：不记，但告诉对方记录开着。
func TestRecordSkipsOpsRequests(t *testing.T) {
	s, st, _ := newTestService(true)
	ctx := reqmeta.With(context.Background(), reqmeta.Meta{UserAgent: chromeUA, Ops: true})
	out, err := s.Record(ctx, Batch{Visitor: testVisitor, Events: views("subs")})
	if err != nil {
		t.Fatal(err)
	}
	if out != (Outcome{Recording: true}) || len(st.inserts) != 0 {
		t.Fatalf("运维请求不该落库：%+v %+v", out, st.inserts)
	}
}

// 鉴权通过以后账号被注销或彻底删除的在途上报：不往他名下写，也不改记成匿名。没登录的一批不挂账号，不去问 identity。
func TestRecordSkipsDeletedAccount(t *testing.T) {
	s, st, _ := newTestService(true)
	gone, alive := uuid.New(), uuid.New()
	users := &fakeUsers{deleted: map[uuid.UUID]bool{gone: true}}
	s.users = users

	out, err := s.Record(authn.With(browserCtx(), authn.Principal{UserID: gone}), Batch{Visitor: testVisitor, Events: views("orders")})
	if err != nil || out != (Outcome{Recording: true}) || len(st.inserts) != 0 {
		t.Fatalf("已注销的账号不该落库：%+v %v %+v", out, err, st.inserts)
	}
	out, err = s.Record(authn.With(browserCtx(), authn.Principal{UserID: alive}), Batch{Visitor: testVisitor, Events: views("orders")})
	if err != nil || out.Accepted != 1 || len(st.inserts) != 1 {
		t.Fatalf("正常账号应照记：%+v %v", out, err)
	}
	if len(users.asked) != 2 || users.asked[0] != gone || users.asked[1] != alive {
		t.Fatalf("登录着的每批都要问一次：%v", users.asked)
	}

	users.asked = nil
	if out, err := s.Record(browserCtx(), Batch{Visitor: testVisitor, Events: views("login")}); err != nil || out.Accepted != 1 {
		t.Fatalf("匿名应照记：%+v %v", out, err)
	}
	// 清单外的事件全被丢掉的一批：没有要写的，不开事务也不问
	if out, err := s.Record(authn.With(browserCtx(), authn.Principal{UserID: alive}), Batch{Visitor: testVisitor, Events: views("no-such-page")}); err != nil || out != (Outcome{Recording: true}) {
		t.Fatalf("空批：%+v %v", out, err)
	}
	if len(users.asked) != 0 {
		t.Fatalf("匿名与空批不该问 identity：%v", users.asked)
	}
}

// 写入预算：全站的用完谁都不记（浏览器这次访问不再报）；只是没登录的那份用完，匿名的不记、登录着的照记。
// 写入量一分钟内不重数，过了再数，降下来就自己恢复。
func TestRecordWriteBudget(t *testing.T) {
	signedIn := authn.With(browserCtx(), authn.Principal{UserID: uuid.New()})
	batch := Batch{Visitor: testVisitor, Events: views("subs")}

	// 两份都差一行没到：照记；数的是过去 24 小时
	s, st, _ := newTestService(true)
	st.all, st.anon = MaxDailyRows-1, MaxDailyAnonymousRows-1
	if out, err := s.Record(browserCtx(), batch); err != nil || out != (Outcome{Recording: true, Accepted: 1}) {
		t.Fatalf("没到预算应照记：%+v %v", out, err)
	}
	if len(st.counted) != 1 || !st.counted[0].Equal(fixedNow.Add(-24*time.Hour)) {
		t.Fatalf("应从 24 小时前数起：%v", st.counted)
	}

	// 没登录的那份用完
	s, st, _ = newTestService(true)
	st.all, st.anon = MaxDailyAnonymousRows, MaxDailyAnonymousRows
	if out, err := s.Record(browserCtx(), batch); err != nil || out != (Outcome{Recording: true}) || len(st.inserts) != 0 {
		t.Fatalf("匿名份额用完：匿名的不记、照回成功：%+v %v %+v", out, err, st.inserts)
	}
	if out, err := s.Record(signedIn, batch); err != nil || out.Accepted != 1 || len(st.inserts) != 1 {
		t.Fatalf("匿名份额用完不该挡登录着的：%+v %v", out, err)
	}
	if len(st.counted) != 1 {
		t.Fatalf("一分钟内应只数一次，实际 %d 次", len(st.counted))
	}

	// 全站的用完，随后量降下来
	s, st, _ = newTestService(true)
	now := fixedNow
	s.now = func() time.Time { return now }
	st.all = MaxDailyRows
	if out, err := s.Record(signedIn, batch); err != nil || out != (Outcome{}) || len(st.inserts) != 0 {
		t.Fatalf("全站预算用完：不记，Recording 为假：%+v %v", out, err)
	}
	st.all = 0
	now = fixedNow.Add(writtenTTL - time.Second)
	if out, _ := s.Record(signedIn, batch); out != (Outcome{}) {
		t.Fatalf("没到重数的时候应沿用上一次的数：%+v", out)
	}
	now = fixedNow.Add(writtenTTL)
	if out, err := s.Record(signedIn, batch); err != nil || out.Accepted != 1 || len(st.counted) != 2 {
		t.Fatalf("到点重数、降下来就恢复：%+v %v 数了 %d 次", out, err, len(st.counted))
	}
}

func TestRecordRejectsBadVisitor(t *testing.T) {
	for _, visitor := range []string{"", "not-a-uuid", uuid.Nil.String()} {
		s, st, sw := newTestService(true)
		_, err := s.Record(browserCtx(), Batch{Visitor: visitor, Events: views("subs")})
		if codeOf(err) != errs.ValidationFailed {
			t.Errorf("访客号 %q 应回校验错误，实际 %v", visitor, err)
		}
		if len(st.inserts) != 0 || len(sw.asked) != 0 {
			t.Errorf("访客号 %q 不该走到开关与落库", visitor)
		}
	}
}

func TestRecordSurfacesFailures(t *testing.T) {
	// 开关读不出来：按内部错误报，不当成「没开」（那会让浏览器这次访问不再报）
	s, st, sw := newTestService(true)
	sw.err = errors.New("db down")
	if _, err := s.Record(browserCtx(), Batch{Visitor: testVisitor, Events: views("subs")}); codeOf(err) != errs.Internal {
		t.Fatalf("开关读失败应是内部错误，实际 %v", err)
	}
	if len(st.inserts) != 0 {
		t.Fatal("开关读失败不该落库")
	}

	s, st, _ = newTestService(true)
	st.err = errors.New("insert failed")
	if _, err := s.Record(browserCtx(), Batch{Visitor: testVisitor, Events: views("subs")}); err == nil {
		t.Fatal("落库失败要报出来")
	}
}

// 一批里一个合规的都没有：不落库，照样回成功。
func TestRecordNothingValid(t *testing.T) {
	s, st, _ := newTestService(true)
	out, err := s.Record(browserCtx(), Batch{Visitor: testVisitor, Events: []Incoming{{Kind: "junk"}, {Kind: KindPageView, Code: "nope"}}})
	if err != nil {
		t.Fatal(err)
	}
	if out != (Outcome{Recording: true}) {
		t.Fatalf("结果 %+v", out)
	}
	for _, rows := range st.inserts {
		if len(rows) != 0 {
			t.Fatalf("不该落下任何行：%+v", rows)
		}
	}
}
