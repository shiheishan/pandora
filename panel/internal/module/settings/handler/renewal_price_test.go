package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/aegispanel/aegis/internal/module/settings/service"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/gin-gonic/gin"
)

type fakeRenewalPrice struct {
	fakeSettings
	v service.RenewalPrice
}

func (f *fakeRenewalPrice) RenewalPrice(context.Context) (service.RenewalPrice, error) {
	return f.v, nil
}

func (f *fakeRenewalPrice) SetRenewalPrice(_ context.Context, v service.RenewalPrice) error {
	f.v = v
	return nil
}

// 续费保持原价：未登录 401；整份写、两项必填；回读最新值。
func TestRenewalPriceRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fake := &fakeRenewalPrice{v: service.RenewalPrice{KeepDays: 3}}
	h := New(fake)
	e := gin.New()
	e.Use(httpx.Errors())
	h.RegisterAdmin(e.Group("/v1"), testKit(h))
	auth := map[string]string{"X-Test-Auth": "1"}

	if rec := do(e, http.MethodGet, "/v1/settings/renewal-price", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("未登录应 401，得到 %d", rec.Code)
	}
	rec := do(e, http.MethodPost, "/v1/settings/renewal-price", `{"keep_price":true,"keep_days":5}`, auth)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存 %d %s", rec.Code, rec.Body.String())
	}
	var out renewalPriceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.KeepPrice || out.KeepDays != 5 {
		t.Fatalf("回读 %+v", out)
	}
	rec = do(e, http.MethodPost, "/v1/settings/renewal-price", `{"keep_price":true}`, auth)
	if rec.Code != http.StatusUnprocessableEntity || errCode(t, rec) != "validation_failed" {
		t.Fatalf("缺 keep_days 应 422，得到 %d %s", rec.Code, rec.Body.String())
	}
}
