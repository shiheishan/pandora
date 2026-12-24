package app

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

// prod-admin 的 admin-op.sh 对 routes.json 里 replay_safe 的路由，在发出后断线、结果看不出来时用同一个幂等键再发一次，
// 靠的是面板对这把键做重放、不执行第二遍。路由要是掉了幂等中间件，再发就是做两遍（重复群发、重复改价），
// 所以这里以登录的管理员逐条发一个不带 Idempotency-Key 的请求：幂等中间件在业务之前就回 400，什么都没执行。
func TestAdminOpReplaySafeRoutesRequireIdempotencyKey(t *testing.T) {
	raw, err := os.ReadFile("../../../.agents/skills/prod-admin/routes.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		ReplaySafe []struct{ Method, Route string } `json:"replay_safe"`
	}
	if err := json.Unmarshal(raw, &table); err != nil || len(table.ReplaySafe) == 0 {
		t.Fatalf("routes.json 的 replay_safe 读不出来：%v", err)
	}
	s := newStack(t)
	_, token := s.admin()
	for _, e := range table.ReplaySafe {
		path := "/v1" + fillParams(e.Route)
		code, body := s.do(s.adm, e.Method, path, "{}", map[string]string{"Authorization": "Bearer " + token})
		if code != http.StatusBadRequest || !strings.Contains(body, "Idempotency-Key") {
			t.Errorf("%s %s 不带 Idempotency-Key 得 %d %s：它不再做幂等重放，从 routes.json 的 replay_safe 里拿掉", e.Method, e.Route, code, body)
		}
	}
}
