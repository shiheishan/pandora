package service

import (
	"context"
	"testing"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

type fakeTraceRules struct {
	got      []TraceRuleInput
	existing bool
}

func (f *fakeTraceRules) AddIPRule(_ context.Context, in TraceRuleInput) (bool, error) {
	f.got = append(f.got, in)
	return f.existing, nil
}

// 溯源页「加入名单」：令牌换明文 IP 后交给名单；拦截不接受本机与内网，放行不限；失效令牌与别人的令牌不调名单。
func TestPGTraceAddRule(t *testing.T) {
	e, ctx, _ := opsEnv(t)
	_, _, _, _, admin, actx := riskUsers(t, e, ctx, "trule", "198.51.100.1")
	sealer, err := e.svc.keys.Sealer()
	if err != nil {
		t.Fatal(err)
	}
	now := e.svc.now()
	fake := &fakeTraceRules{}
	e.svc.UseTraceRules(fake)

	t.Run("public ip is added with the given fields", func(t *testing.T) {
		tok := traceToken(sealer, admin, "198.51.100.23", now)
		res, err := e.svc.TraceAddRule(actx, TraceRuleRequest{Token: tok, Action: "deny", Scope: "subscription", Note: "n", ExpiresMinutes: 10080})
		if err != nil {
			t.Fatal(err)
		}
		if res.Existing || len(fake.got) != 1 {
			t.Fatalf("res=%+v got=%+v", res, fake.got)
		}
		g := fake.got[0]
		if g.IP != "198.51.100.23" || g.Action != "deny" || g.Scope != "subscription" || g.ExpiresMinutes != 10080 {
			t.Fatalf("交给名单的内容不对：%+v", g)
		}
	})

	t.Run("existing rule is reported", func(t *testing.T) {
		fake.existing = true
		defer func() { fake.existing = false }()
		tok := traceToken(sealer, admin, "198.51.100.24", now)
		res, err := e.svc.TraceAddRule(actx, TraceRuleRequest{Token: tok, Action: "allow", Scope: "all"})
		if err != nil || !res.Existing {
			t.Fatalf("res=%+v err=%v", res, err)
		}
	})

	t.Run("deny refuses loopback and private, allow does not", func(t *testing.T) {
		n := len(fake.got)
		for _, ip := range []string{"127.0.0.1", "10.1.2.3", "192.168.0.9", "::1", "169.254.1.1"} {
			tok := traceToken(sealer, admin, ip, now)
			_, err := e.svc.TraceAddRule(actx, TraceRuleRequest{Token: tok, Action: "deny", Scope: "all"})
			if err == nil || errs.As(err).Code != errs.ValidationFailed {
				t.Fatalf("%s 应被拒：%v", ip, err)
			}
		}
		if len(fake.got) != n {
			t.Fatalf("被拒的不该调名单：%+v", fake.got[n:])
		}
		tok := traceToken(sealer, admin, "127.0.0.1", now)
		if _, err := e.svc.TraceAddRule(actx, TraceRuleRequest{Token: tok, Action: "allow", Scope: "all"}); err != nil {
			t.Fatalf("放行本机应可以：%v", err)
		}
	})

	t.Run("bad or foreign token never reaches the rule list", func(t *testing.T) {
		n := len(fake.got)
		other := traceToken(sealer, admin, "198.51.100.77", now)
		for name, tok := range map[string]string{"empty": "", "garbage": "abc", "tampered": tamperBase64URLToken(other)} {
			_, err := e.svc.TraceAddRule(actx, TraceRuleRequest{Token: tok, Action: "deny", Scope: "all"})
			if err == nil || errs.As(err).Code != errs.ValidationFailed {
				t.Fatalf("%s 应被拒：%v", name, err)
			}
		}
		if len(fake.got) != n {
			t.Fatalf("坏令牌不该调名单")
		}
	})
}
