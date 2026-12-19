package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// 只由 rollback-compat 单独运行。新版真路由造数，两次 serve 共用同一个进程专用库和会话。
func TestRollbackGiftCards(t *testing.T) {
	current, candidate, dsn := rollbackBins(t)
	e := giftSetup(t)
	s := e.s
	payload := fmt.Sprintf(`{"plan_id":"%s","price_id":"%s","count":1}`, e.planID, e.priceID)
	before := e.balance(e.resUID)
	if st, _ := s.api(s.pub, e.resTok, http.MethodPost, "/v1/me/reseller/open", payload); st != 201 && st != 200 {
		t.Fatalf("普通开通 HTTP %d", st)
	}
	ids, unit := e.open(e.resTok, 1)
	_, codes := e.reveal(e.resTok, ids[0])
	code := codes[ids[0]]
	status, body := e.shopRedeem(code, randHex(64))
	var h holding
	if status != 200 || json.Unmarshal([]byte(body), &h) != nil || h.Link == "" {
		t.Fatalf("兑换 HTTP %d", status)
	}
	var shop string
	s.scan(`SELECT subscription_id::text FROM reseller_gift_cards WHERE id=? AND redeemed_at IS NOT NULL`, []any{ids[0]}, &shop)
	if shop == "" || unit != 800 || e.balance(e.resUID) != before-2*unit {
		t.Fatal("本店管理码的订阅或两笔扣款不符")
	}
	e.release(false)
	entries := s.count(`SELECT count(*) FROM ledger_entries`)
	rollbackDB(t, s, dsn)
	lookup := fmt.Sprintf(`{"code":%q}`, code)
	for _, phase := range []struct{ name, bin string }{{"candidate", candidate}, {"again", current}} {
		t.Run(phase.name, func(t *testing.T) {
			call := serveRollbackGift(t, phase.bin, e.resTok)
			const root = "/v1/me/reseller/subscriptions"
			var page struct{ Total int }
			if json.Unmarshal(call(root, "", 200), &page) != nil || page.Total != 2 {
				t.Error("分销列表应含普通订阅与本店管理码的订阅")
			}
			var got struct {
				SubscriptionID string `json:"subscription_id"`
			}
			if json.Unmarshal(call("/v1/me/reseller/gift-cards/lookup", lookup, 200), &got) != nil || got.SubscriptionID != shop {
				t.Error("本店查不到兑换出的订阅")
			}
			call(root+"/"+shop+"/rotate", `{}`, 200)
			// 回滚候选可能仍是预付版，不认识新字段。按该程序的卡列表选择合法请求，验证发布开关。
			giftPayload := payload
			if phase.name == "again" || strings.Contains(string(call("/v1/me/reseller/gift-cards", "", 200)), `"pay_on_redeem"`) {
				giftPayload = e.openBody(1)
			}
			call("/v1/me/reseller/gift-cards/open", giftPayload, 503)
		})
		if e.balance(e.resUID) != before-2*unit || s.count(`SELECT count(*) FROM ledger_entries`) != entries {
			t.Errorf("%s: 余额或分录发生变化", phase.name)
		}
		s.assertLedgerBalanced()
	}
	t.Run("unredeemed", func(t *testing.T) {
		// 回滚后照样能兑换新版发的本店管理码。
		e.release(true)
		pending, price := e.open(e.resTok, 1)
		_, revealed := e.reveal(e.resTok, pending[0])
		e.release(false)
		call := serveRollbackGift(t, candidate, e.resTok)
		var got holding
		data := call("/v1/redeem", fmt.Sprintf(`{"code":%q,"retry_token":%q}`, revealed[pending[0]], randHex(64)), 200)
		if json.Unmarshal(data, &got) != nil || got.Link == "" || e.balance(e.resUID) != before-2*unit-price {
			t.Fatal("回滚后新卡无法按店铺管理规则结算")
		}
		call("/v1/me/reseller/gift-cards/lookup", fmt.Sprintf(`{"code":%q}`, revealed[pending[0]]), 200)
		s.assertLedgerBalanced()
	})
}

// rollbackBins 回新版与候选（上一生产）程序的绝对路径与维护库；不是回滚兼容检查（.github/scripts/rollback-compat.sh）就跳过。
func rollbackBins(t *testing.T) (current, candidate string, dsn *url.URL) {
	t.Helper()
	current = os.Getenv("ROLLBACK_NEW_BIN")
	if current == "" {
		t.Skip("仅回滚兼容检查运行")
	}
	candidate = os.Getenv("ROLLBACK_CANDIDATE_BIN")
	dsn, err := url.Parse(os.Getenv("PANDORA_TEST_DATABASE_URL"))
	if !filepath.IsAbs(current) || !filepath.IsAbs(candidate) || err != nil || dsn.Path == "" {
		t.Fatal("需要两个程序的绝对路径与维护库")
	}
	return current, candidate, dsn
}

// rollbackDB 让之后起的 serve 连本栈的进程专用库与 miniredis（会话、幂等键与新版共用）。
// 在 newStack 之后调：testConfig 的 t.Setenv 给了两边相同的 JWT 与封存密钥，这里只换库与 Redis。
func rollbackDB(t *testing.T, s *stack, dsn *url.URL) {
	t.Helper()
	var db string
	s.scan(`SELECT current_database()`, nil, &db)
	u := *dsn
	u.Path = "/" + db
	t.Setenv("PANDORA_DATABASE_URL", u.String())
	t.Setenv("PANDORA_DATABASE_MIGRATION_URL", "")
	t.Setenv("PANDORA_REDIS_URL", "redis://"+s.mr.Addr()+"/0")
}

// serveRollbackGift：每次请求只发送一种身份，兑换接口走分销域名。
func serveRollbackGift(t *testing.T, bin, token string) func(string, string, int) []byte {
	t.Helper()
	do := rollbackServe(t, bin)
	return func(path, body string, want int) []byte {
		t.Helper()
		method := http.MethodGet
		if body != "" {
			method = http.MethodPost
		}
		hdr := map[string]string{"Authorization": "Bearer " + token}
		if path == "/v1/redeem" || strings.HasPrefix(path, "/v1/redeem/") {
			hdr = map[string]string{"Host": "rsub.example.test"}
		}
		st, data := do(false, method, path, body, hdr)
		if st != want {
			t.Errorf("%s HTTP %d，期望 %d", filepath.Base(path), st, want)
		}
		return data
	}
}

// rollbackServe 起 bin serve（用户端 9000、后台 9001），回发请求的函数：admin 为真打后台；hdr 的 Host 设成请求的主机名；
// 写请求自动带新的 Idempotency-Key。不打印子进程日志、请求或响应（含卡密、令牌和订阅链接）。
func rollbackServe(t *testing.T, bin string) func(admin bool, method, path, body string, hdr map[string]string) (int, []byte) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), bin, "serve")
	if err := cmd.Start(); err != nil {
		t.Fatal("serve 启动失败")
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	t.Cleanup(client.CloseIdleConnections)
	const pub, adm = "http://127.0.0.1:9000", "http://127.0.0.1:9001"
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("serve 未就绪")
		}
		if ready(&client, pub) && ready(&client, adm) {
			break
		}
	}
	return func(admin bool, method, path, body string, hdr map[string]string) (int, []byte) {
		t.Helper()
		base := pub
		if admin {
			base = adm
		}
		req, err := http.NewRequestWithContext(t.Context(), method, base+path, strings.NewReader(body))
		if err != nil {
			t.Fatal("构造请求失败")
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if method != http.MethodGet {
			req.Header.Set("Idempotency-Key", uuid.NewString())
		}
		for k, v := range hdr {
			if k == "Host" {
				req.Host = v
			} else {
				req.Header.Set(k, v)
			}
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal("请求失败")
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal("读响应失败")
		}
		return resp.StatusCode, data
	}
}

func ready(c *http.Client, base string) bool {
	resp, err := c.Get(base + "/readyz")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
