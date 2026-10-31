package handler

// 防御规则接口的 handler 测试：不连库，测登录、重新认证、请求体严格性、校验与 DTO 形状（对照前端 schemas）。

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

func TestDefenseRulesRoutesRequireLogin(t *testing.T) {
	e := newDefenseEngine(false, &poolReauthStub{})
	for _, r := range [][2]string{
		{http.MethodGet, "/v1/node-defense/rules"},
		{http.MethodPost, "/v1/node-defense/rules"},
		{http.MethodPost, "/v1/node-defense/rules/1/confirm"},
		{http.MethodDelete, "/v1/node-defense/rules/1"},
		{http.MethodPut, "/v1/node-defense/policy"},
	} {
		poolExpectErr(t, doPool(e, r[0], r[1], `{}`), errs.Unauthorized, "")
	}
}

// 所有写操作必须重新认证，且在解析请求体 / 路径之前就拦下。
func TestDefenseRulesWritesNeedReauth(t *testing.T) {
	for _, r := range [][3]string{
		{http.MethodPost, "/v1/node-defense/rules", `{"prefix":"203.0.113.9","level":4,"ttl_seconds":600}`},
		{http.MethodPost, "/v1/node-defense/rules/7/confirm", `{}`},
		{http.MethodDelete, "/v1/node-defense/rules/not-a-number", ``},
		{http.MethodPut, "/v1/node-defense/policy", `{"mode":"enforce","note":"x"}`},
	} {
		stub := &poolReauthStub{deny: true}
		e := newDefenseEngine(true, stub)
		poolExpectErr(t, doPool(e, r[0], r[1], r[2]), errs.ReauthRequired, "")
		if stub.calls != 1 {
			t.Fatalf("%s %s 重认证调用 %d 次", r[0], r[1], stub.calls)
		}
	}
}

func TestDefenseRulesReadSkipsReauth(t *testing.T) {
	stub := &poolReauthStub{deny: true}
	e := newDefenseEngine(true, stub)
	defer func() { _ = recover() }() // service 没连库，走到 service 就会 panic；只看有没有被重认证拦
	doPool(e, http.MethodGet, "/v1/node-defense/rules", "")
	if stub.calls != 0 {
		t.Fatalf("读接口不该要求重认证，调用了 %d 次", stub.calls)
	}
}

func TestDefenseRuleCreateRejectsBadBodyAndFields(t *testing.T) {
	e := newDefenseEngine(true, &poolReauthStub{})
	post := func(body string) *httptest.ResponseRecorder {
		return doPool(e, http.MethodPost, "/v1/node-defense/rules", body)
	}
	poolExpectErr(t, post(`{"prefix":"203.0.113.9","level":4,"ttl_seconds":600,"bogus":1}`), errs.BadRequest, "")
	poolExpectErr(t, post(`not json`), errs.BadRequest, "")
	poolExpectErr(t, post(`{"prefix":"203.0.113.9","level":"4"}`), errs.BadRequest, "")
	// 校验都在碰库前，按字段指出
	poolExpectErr(t, post(`{}`), errs.ValidationFailed, "prefix")
	poolExpectErr(t, post(`{"prefix":"10.1.2.3","level":4,"ttl_seconds":600}`), errs.ValidationFailed, "prefix")
	poolExpectErr(t, post(`{"prefix":"203.0.0.0/8","level":4,"ttl_seconds":600}`), errs.ValidationFailed, "prefix")
	poolExpectErr(t, post(`{"prefix":"203.0.113.9","level":3,"ttl_seconds":600}`), errs.ValidationFailed, "level")
	poolExpectErr(t, post(`{"prefix":"203.0.113.9","level":4,"ttl_seconds":90000}`), errs.ValidationFailed, "ttl")
	poolExpectErr(t, post(`{"prefix":"203.0.113.9","level":5,"ttl_seconds":600}`), errs.ValidationFailed, "ttl")
	poolExpectErr(t, post(`{"prefix":"203.0.113.9","level":4,"ttl_seconds":-1}`), errs.ValidationFailed, "ttl")
	poolExpectErr(t, post(`{"prefix":"203.0.113.9","level":4,"ttl_seconds":9223372036854775807}`), errs.ValidationFailed, "ttl")
}

func TestDefenseRuleIDAndPolicyValidation(t *testing.T) {
	e := newDefenseEngine(true, &poolReauthStub{})
	poolExpectErr(t, doPool(e, http.MethodDelete, "/v1/node-defense/rules/abc", ""), errs.NotFound, "")
	poolExpectErr(t, doPool(e, http.MethodDelete, "/v1/node-defense/rules/0", ""), errs.NotFound, "")
	poolExpectErr(t, doPool(e, http.MethodPost, "/v1/node-defense/rules/-3/confirm", `{}`), errs.NotFound, "")
	poolExpectErr(t, doPool(e, http.MethodPost, "/v1/node-defense/rules/3/confirm", `{"bogus":1}`), errs.BadRequest, "")
	poolExpectErr(t, doPool(e, http.MethodPut, "/v1/node-defense/policy", `{"mode":"enforce","note":"x","bogus":1}`), errs.BadRequest, "")
	poolExpectErr(t, doPool(e, http.MethodPut, "/v1/node-defense/policy", `{"mode":"bogus","note":"x"}`), errs.ValidationFailed, "mode")
	poolExpectErr(t, doPool(e, http.MethodPut, "/v1/node-defense/policy", `{"mode":"off"}`), errs.ValidationFailed, "note")
	// 策略键：只认 cn_datacenter / greylist；两种键的 mode / note 校验一样在碰库前
	put := func(body string) *httptest.ResponseRecorder {
		return doPool(e, http.MethodPut, "/v1/node-defense/policy", body)
	}
	poolExpectErr(t, put(`{"key":"nope","mode":"monitor","note":"x"}`), errs.ValidationFailed, "key")
	poolExpectErr(t, put(`{"key":"greylist","mode":"bogus","note":"x"}`), errs.ValidationFailed, "mode")
	poolExpectErr(t, put(`{"key":"greylist","mode":"monitor"}`), errs.ValidationFailed, "note")
	poolExpectErr(t, put(`{"key":"cn_datacenter","mode":"bogus","note":"x"}`), errs.ValidationFailed, "mode")
}

func TestDefenseRulesOverviewShape(t *testing.T) {
	at := time.Date(2026, 10, 12, 8, 0, 0, 0, time.UTC)
	empty := jsonMap(t, rulesOverviewFrom(service.RulesOverview{}))
	poolExpectKeys(t, poolSortedKeys(empty), "signer_ready", "bundle", "policy", "pending", "rules", "nodes")
	if empty["bundle"] != nil {
		t.Fatalf("还没签发过 bundle 应为 null：%v", empty["bundle"])
	}
	for _, k := range []string{"rules", "nodes"} {
		if arr, ok := empty[k].([]any); !ok || len(arr) != 0 {
			t.Fatalf("%s 没有数据时应是 []：%v", k, empty[k])
		}
	}
	if gr, ok := empty["policy"].(map[string]any)["gate_reasons"].([]any); !ok || len(gr) != 0 {
		t.Fatal("gate_reasons 应是 []")
	}

	exp := at.Add(time.Hour)
	full := jsonMap(t, rulesOverviewFrom(service.RulesOverview{
		SignerReady: true, Pending: 1,
		Bundle: &service.DefenseBundleInfo{Seq: 3, KeyID: "0123456789abcdef", IssuedAt: at, Rules: 5, Manual: 1, Auto: 1, Policy: 3, Skipped: 1, PolicyMode: "monitor", Notes: []string{"x"}},
		Policy: service.DefensePolicy{Key: "cn_datacenter", Mode: "monitor", Revision: 2, Note: "n", UpdatedAt: at}, IntelLoaded: true, GateOK: false, GateReasons: []string{"观察不满 30 天"},
		Rules: []service.DefenseRule{{ID: 9, Prefix: netip.MustParsePrefix("203.0.113.9/32"), Level: 4, Reason: 2, Origin: "auto", Status: "active", Strikes: 2,
			TTL: time.Hour, CreatedAt: at, ExpiresAt: exp, Evidence: []service.RuleEvidence{{Code: "score", Points: 90, Detail: "severe"}}}},
		Nodes: []service.RulesNode{{ServerID: "s1", Name: "hk", ReportedAt: at, RulesSeq: 3, RulesActive: 5}},
	}))
	b := full["bundle"].(map[string]any)
	poolExpectKeys(t, poolSortedKeys(b), "seq", "key_id", "issued_at", "rules", "manual", "auto", "policy", "skipped", "policy_mode", "notes")
	poolExpectKeys(t, poolSortedKeys(full["policy"].(map[string]any)), "key", "mode", "revision", "note", "updated_at", "intel_loaded", "gate_ok", "gate_reasons")
	r := full["rules"].([]any)[0].(map[string]any)
	poolExpectKeys(t, poolSortedKeys(r), "id", "prefix", "level", "reason", "origin", "status", "note", "evidence", "strikes", "ttl_seconds",
		"created_at", "expires_at", "activated_at", "confirmed_at", "revoked_at")
	if r["prefix"] != "203.0.113.9/32" || r["ttl_seconds"].(float64) != 3600 || r["expires_at"] != "2026-10-12T09:00:00Z" || r["activated_at"] != nil {
		t.Fatalf("规则 %v", r)
	}
	if ev := r["evidence"].([]any); len(ev) != 1 || ev[0].(map[string]any)["code"] != "score" {
		t.Fatalf("证据 %v", r["evidence"])
	}
	// 没有证据时是 []，不是 null
	none := jsonMap(t, ruleFrom(service.DefenseRule{Prefix: netip.MustParsePrefix("203.0.113.9/32")}))
	if arr, ok := none["evidence"].([]any); !ok || len(arr) != 0 {
		t.Fatalf("evidence 没有时应是 []：%v", none["evidence"])
	}
	n := full["nodes"].([]any)[0].(map[string]any)
	poolExpectKeys(t, poolSortedKeys(n), "server_id", "name", "reported_at", "rules_seq", "rules_active", "rules_rejected", "breaker_trips", "rule_drops", "would_rule_drop")
}
