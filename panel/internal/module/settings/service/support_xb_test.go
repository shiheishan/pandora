package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func newSupportService(st *kvStore, al *auditLog) *Service {
	return newService(st, fakeTx{}, nil, nil, al)
}

func TestValidateSupportRules(t *testing.T) {
	cases := []struct {
		name   string
		rules  SupportRules
		field  string
		wantOK bool
	}{
		{name: "max_open=0", rules: SupportRules{MaxOpenTickets: 0, AutoCloseHours: 72}, field: "max_open_tickets"},
		{name: "max_open=51", rules: SupportRules{MaxOpenTickets: 51, AutoCloseHours: 72}, field: "max_open_tickets"},
		{name: "max_open=1", rules: SupportRules{MaxOpenTickets: 1, AutoCloseHours: 1}, wantOK: true},
		{name: "max_open=8", rules: SupportRules{MaxOpenTickets: 8, AutoCloseHours: 720}, wantOK: true},
		{name: "auto_close=0", rules: SupportRules{MaxOpenTickets: 5}, field: "auto_close_hours"},
		{name: "auto_close=721", rules: SupportRules{MaxOpenTickets: 5, AutoCloseHours: 721}, field: "auto_close_hours"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateSupportRules(tc.rules)
			if tc.wantOK {
				if err != nil {
					t.Fatalf("err: %v", err)
				}
				return
			}
			assertFieldValidation(t, err, tc.field)
		})
	}
}

func TestSupportRulesDefaultsEmptyStore(t *testing.T) {
	st := &kvStore{kv: map[string]json.RawMessage{}}
	s := newSupportService(st, &auditLog{})
	rules, err := s.SupportRules(context.Background())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rules.MaxOpenTickets != DefaultSupportMaxOpenTickets {
		t.Fatalf("max_open_tickets: %d want %d", rules.MaxOpenTickets, DefaultSupportMaxOpenTickets)
	}
}

func TestSetSupportRulesMaxOpenTickets(t *testing.T) {
	ctx := context.Background()
	st := &kvStore{kv: map[string]json.RawMessage{}}
	s := newSupportService(st, &auditLog{})

	if err := s.SetSupportRules(ctx, SupportRulesUpdate{WaitForReply: false, MaxOpenTickets: 8}); err != nil {
		t.Fatal(err)
	}
	rules, err := s.SupportRules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rules.MaxOpenTickets != 8 {
		t.Fatalf("read back: %d", rules.MaxOpenTickets)
	}

	err = s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 0})
	assertFieldValidation(t, err, "max_open_tickets")

	err = s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 51})
	assertFieldValidation(t, err, "max_open_tickets")
}

func TestSupportRulesInvalidStoredMaxOpenFallsBack(t *testing.T) {
	st := &kvStore{kv: map[string]json.RawMessage{
		keySupportMaxOpenTickets: json.RawMessage(`0`),
	}}
	s := newSupportService(st, &auditLog{})
	rules, err := s.SupportRules(context.Background())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rules.MaxOpenTickets != DefaultSupportMaxOpenTickets {
		t.Fatalf("invalid stored: %d want %d", rules.MaxOpenTickets, DefaultSupportMaxOpenTickets)
	}
}

func TestSupportFormNotice(t *testing.T) {
	ctx := context.Background()
	st := &kvStore{kv: map[string]json.RawMessage{}}
	s := newSupportService(st, &auditLog{})

	rules, err := s.SupportRules(ctx)
	if err != nil || rules.FormNotice != "" {
		t.Fatalf("default notice %q err %v", rules.FormNotice, err)
	}

	in := "  连不上？先试这三步\r\n1. 换个网络\r\n2. 更新客户端\r\n3. 更新订阅  \n"
	if err := s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 5, FormNotice: &in}); err != nil {
		t.Fatal(err)
	}
	rules, err = s.SupportRules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := "连不上？先试这三步\n1. 换个网络\n2. 更新客户端\n3. 更新订阅"; rules.FormNotice != want {
		t.Fatalf("notice %q want %q", rules.FormNotice, want)
	}

	// 只有空白算清空
	blank := " \n "
	if err := s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 5, FormNotice: &blank}); err != nil {
		t.Fatal(err)
	}
	if rules, _ = s.SupportRules(ctx); rules.FormNotice != "" {
		t.Fatalf("blank notice kept %q", rules.FormNotice)
	}

	// 按字符计数：上限个汉字可以，多一个不行
	ok := strings.Repeat("字", SupportFormNoticeMax)
	if err := s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 5, FormNotice: &ok}); err != nil {
		t.Fatalf("max runes: %v", err)
	}
	tooLong := ok + "字"
	err = s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 5, FormNotice: &tooLong})
	assertFieldValidation(t, err, "form_notice")

	// PG 的 jsonb 不收 NUL：校验时拦成字段错误，不能到写库才 500
	nul := "a\x00b"
	err = s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 5, FormNotice: &nul})
	assertFieldValidation(t, err, "form_notice")
}

func TestSupportFormNoticeOmittedKeepsStored(t *testing.T) {
	ctx := context.Background()
	st := &kvStore{kv: map[string]json.RawMessage{}}
	s := newSupportService(st, &auditLog{})

	notice := "先更新订阅"
	if err := s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 5, FormNotice: &notice}); err != nil {
		t.Fatal(err)
	}
	// 旧版后台页面不带 form_notice：只改上限，提示沿用库里的值
	if err := s.SetSupportRules(ctx, SupportRulesUpdate{WaitForReply: true, MaxOpenTickets: 6}); err != nil {
		t.Fatal(err)
	}
	rules, err := s.SupportRules(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rules.FormNotice != notice || rules.MaxOpenTickets != 6 || !rules.WaitForReply {
		t.Fatalf("omitted notice: %+v", rules)
	}
}

func TestSupportFormNoticeInvalidStoredFallsBack(t *testing.T) {
	st := &kvStore{kv: map[string]json.RawMessage{keySupportFormNotice: json.RawMessage(`123`)}}
	s := newSupportService(st, &auditLog{})
	rules, err := s.SupportRules(context.Background())
	if err != nil || rules.FormNotice != "" {
		t.Fatalf("notice %q err %v", rules.FormNotice, err)
	}
}

func TestSupportAutoReply(t *testing.T) {
	ctx := context.Background()
	st := &kvStore{kv: map[string]json.RawMessage{}}
	s := newSupportService(st, &auditLog{})

	if rules, err := s.SupportRules(ctx); err != nil || rules.AutoReply != "" {
		t.Fatalf("缺省应不自动回复：%q err %v", rules.AutoReply, err)
	}
	in := "  请写清哪里出错\r\n并附上截图 "
	if err := s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 5, AutoReply: &in}); err != nil {
		t.Fatal(err)
	}
	// 旧版后台页面不带 auto_reply：保留原值
	if err := s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 6}); err != nil {
		t.Fatal(err)
	}
	if rules, err := s.SupportRules(ctx); err != nil || rules.AutoReply != "请写清哪里出错\n并附上截图" {
		t.Fatalf("auto_reply %q err %v", rules.AutoReply, err)
	}
	for _, bad := range []string{strings.Repeat("字", SupportAutoReplyMax+1), "a\x00b"} {
		assertFieldValidation(t, s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 5, AutoReply: &bad}), "auto_reply")
	}
}

func TestSupportAutoCloseHours(t *testing.T) {
	ctx := context.Background()
	// 库里残留 11-20 以前的旧键：不能生效，仍是缺省 72
	st := &kvStore{kv: map[string]json.RawMessage{"support.auto_close_hours": json.RawMessage(`1`)}}
	s := newSupportService(st, &auditLog{})
	if rules, err := s.SupportRules(ctx); err != nil || rules.AutoCloseHours != 72 {
		t.Fatalf("缺省 %d err %v", rules.AutoCloseHours, err)
	}
	h := 24
	if err := s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 5, AutoCloseHours: &h}); err != nil {
		t.Fatal(err)
	}
	// 旧版后台页面不带这个字段：保留原值
	if err := s.SetSupportRules(ctx, SupportRulesUpdate{MaxOpenTickets: 6}); err != nil {
		t.Fatal(err)
	}
	if rules, err := s.SupportRules(ctx); err != nil || rules.AutoCloseHours != 24 {
		t.Fatalf("保存后 %d err %v", rules.AutoCloseHours, err)
	}
	// 手改坏的 0 不能变成「立刻全关」
	st.kv[keySupportAutoCloseHours] = json.RawMessage(`0`)
	if rules, err := s.SupportRules(ctx); err != nil || rules.AutoCloseHours != 72 {
		t.Fatalf("非法值 %d err %v", rules.AutoCloseHours, err)
	}
}
