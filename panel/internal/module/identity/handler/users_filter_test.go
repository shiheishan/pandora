package handler

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

func TestParseUsersFilterAll(t *testing.T) {
	raw := `{"q":"a","status":["active"],"group_id":"none","sub_state":"expired","email_verified":true,` +
		`"email_domain":"example.test","created_from":"2026-11-01T00:00:00+08:00","created_to":"2026-11-08T00:00:00Z",` +
		`"last_login_from":"2026-10-01T00:00:00Z","last_login_to":"2026-10-02T00:00:00Z","never_logged_in":false,` +
		`"has_referrer":true,"referrer":"inv","invitees_min":3,"has_note":true,"note":"vip"}`
	f, err := parseUsersFilter(raw)
	if err != nil {
		t.Fatal(err)
	}
	if f.Query != "a" || len(f.Statuses) != 1 || !f.NoGroup || f.SubState != "expired" || f.EmailDomain != "example.test" ||
		f.Referrer != "inv" || f.InviteesMin != 3 || f.Note != "vip" {
		t.Fatalf("文本与枚举字段 %+v", f)
	}
	if f.EmailVerified == nil || !*f.EmailVerified || f.NeverLoggedIn == nil || *f.NeverLoggedIn ||
		f.HasReferrer == nil || !*f.HasReferrer || f.HasNote == nil || !*f.HasNote {
		t.Fatalf("布尔字段 %+v", f)
	}
	if f.CreatedFrom == nil || !f.CreatedFrom.Equal(time.Date(2026, 10, 31, 16, 0, 0, 0, time.UTC)) {
		t.Fatalf("created_from %v", f.CreatedFrom)
	}
	if f.CreatedTo == nil || f.LastLoginFrom == nil || f.LastLoginTo == nil {
		t.Fatalf("时间字段 %+v", f)
	}
}

func TestParseUsersFilterSubscriptionAndMoney(t *testing.T) {
	plan := "11111111-2222-4333-8444-555555555555"
	raw := `{"plan_id":"` + plan + `","expire_from":"2026-11-10T00:00:00Z","expire_to":"2026-11-20T00:00:00Z",` +
		`"trial":true,"balance_min":150,"balance_max":99900}`
	f, err := parseUsersFilter(raw)
	if err != nil {
		t.Fatal(err)
	}
	if f.PlanID == nil || f.PlanID.String() != plan || f.Trial == nil || !*f.Trial {
		t.Fatalf("套餐与试用 %+v", f)
	}
	if f.ExpireFrom == nil || f.ExpireTo == nil || !f.ExpireTo.Equal(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("到期区间 %v ~ %v", f.ExpireFrom, f.ExpireTo)
	}
	// 余额按整数分收，换成元：150 分 = 1.50 元
	if f.BalanceMin == nil || f.BalanceMin.String() != "1.5" || f.BalanceMax == nil || f.BalanceMax.String() != "999" {
		t.Fatalf("余额区间 %v ~ %v", f.BalanceMin, f.BalanceMax)
	}
	// 0 是有意义的值（余额恰为 0），不能当成没填
	f, err = parseUsersFilter(`{"balance_max":0}`)
	if err != nil || f.BalanceMax == nil || !f.BalanceMax.IsZero() || f.BalanceMin != nil {
		t.Fatalf("balance_max=0：%+v %v", f, err)
	}
}

func TestParseUsersFilterEmptyIsNoFilter(t *testing.T) {
	for _, raw := range []string{"", "{}"} {
		f, err := parseUsersFilter(raw)
		if err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		if f.Query != "" || f.Statuses != nil || f.NoGroup || f.GroupID != nil || f.EmailVerified != nil || f.CreatedFrom != nil {
			t.Fatalf("%q 应当不筛：%+v", raw, f)
		}
	}
}

func TestParseUsersFilterRejects(t *testing.T) {
	cases := map[string]string{
		`{`:                              "filter",
		`[]`:                             "filter",
		`{"unknown":1}`:                  "filter",
		`{"q":"a"} {"q":"b"}`:            "filter",
		`{"group_id":"bogus"}`:           "group_id",
		`{"created_from":"yesterday"}`:   "created_from",
		`{"last_login_to":"2026-11-01"}`: "last_login_to",
		`{"invitees_min":"3"}`:           "filter",
		`{"email_verified":"yes"}`:       "filter",
		`{"plan_id":"bogus"}`:            "plan_id",
		`{"expire_from":"tomorrow"}`:     "expire_from",
		`{"expire_to":"2026-11-01"}`:     "expire_to",
		`{"trial":"yes"}`:                "filter",
		`{"balance_min":"5"}`:            "filter",
		`{"balance_max":1.5}`:            "filter",
	}
	for raw, field := range cases {
		_, err := parseUsersFilter(raw)
		if err == nil {
			t.Fatalf("%s 应被拒", raw)
		}
		if got := errs.As(err).Fields[field]; got == "" {
			t.Fatalf("%s 应标 %s：%v", raw, field, errs.As(err).Fields)
		}
	}
}

func TestListUsersFilterFieldErrors(t *testing.T) {
	e := newEngine(&fakeSvc{}, true, nil)
	w := do(e, http.MethodGet, "/v1/users?filter="+url.QueryEscape(`{"created_from":"x","group_id":"y"}`), "")
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d %s", w.Code, w.Body)
	}
	fields := errFields(t, w.Body.Bytes())
	if fields["created_from"] == "" || fields["group_id"] == "" {
		t.Fatalf("fields %v", fields)
	}
	// filter 超过 4096 字节在绑定处就拒
	w = do(e, http.MethodGet, "/v1/users?filter="+strings.Repeat("a", 4097), "")
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("超长 filter status %d", w.Code)
	}
}
