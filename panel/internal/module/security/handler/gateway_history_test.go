package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/aegispanel/aegis/internal/module/security/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/aegispanel/aegis/internal/pkg/route"
	"github.com/gin-gonic/gin"
)

type historyFake struct {
	Service
	called bool
}

func (f *historyFake) ListGatewayHistory(_ context.Context, q service.GatewayHistoryFilter) (service.GatewayHistoryList, error) {
	f.called = true
	return service.GatewayHistoryList{Rows: []service.GatewayHistoryRow{}, Total: 0}, nil
}
func TestGatewayHistoryHTTP(t *testing.T) {
	for _, logged := range []bool{false, true} {
		f := &historyFake{}
		gin.SetMode(gin.TestMode)
		e := gin.New()
		e.Use(httpx.Errors())
		auth := func(c *gin.Context) {
			if !logged {
				c.Abort()
				return
			}
			c.Next()
		}
		if !logged {
			auth = func(c *gin.Context) { c.Abort(); c.Status(http.StatusUnauthorized) }
		}
		New(f).RegisterAdmin(e.Group("/v1"), route.Kit{RequireAuth: auth, Idempotency: func(string) gin.HandlerFunc { return func(c *gin.Context) { c.Next() } }})
		w := doPool(e, http.MethodGet, "/v1/guard/gateway-history", "")
		if !logged {
			if w.Code != 401 || f.called {
				t.Fatal("历史路由必须登录")
			}
			continue
		}
		if w.Code != 200 || !f.called {
			t.Fatalf("查询失败: %d %s", w.Code, w.Body)
		}
		var data map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		poolExpectKeys(t, poolSortedKeys(data), "rows", "total")
		f.called = false
		for _, query := range []string{"?user_id=wrong", "?offset=bad", "?limit=0"} {
			w = doPool(e, http.MethodGet, "/v1/guard/gateway-history"+query, "")
			if w.Code != errs.New(errs.ValidationFailed).Status() || f.called {
				t.Fatalf("非法筛选未被拒绝: %s %d", query, w.Code)
			}
		}
	}
}
