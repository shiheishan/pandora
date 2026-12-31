package handler

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/aegispanel/aegis/internal/module/promo/service"
	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/google/uuid"
)

// offersSvc 只实现展示券用到的两个方法，别的沿用 fakeSvc。
type offersSvc struct {
	fakeSvc
	displayID uuid.UUID
	audience  []string
	offers    []service.Offer
	offersFor uuid.UUID
}

func (f *offersSvc) SetDisplay(_ context.Context, id uuid.UUID, audience []string) error {
	f.displayID, f.audience = id, audience
	return nil
}

func (f *offersSvc) Offers(_ context.Context, userID uuid.UUID) ([]service.Offer, error) {
	f.offersFor = userID
	return f.offers, nil
}

func TestSetCouponDisplay(t *testing.T) {
	f := &offersSvc{}
	e := newEngine(f, &authn.Principal{UserID: uuid.New(), SessionID: "s", Audience: authn.AudienceAdmin})
	cid := uuid.New()
	path := "/v1/coupons/" + cid.String() + "/display"

	if w := do(e, http.MethodPost, "/v1/coupons/not-a-uuid/display", `{"audience":[]}`); w.Code != http.StatusNotFound {
		t.Fatalf("坏 id：%d", w.Code)
	}
	// audience 必填：整个不带是 422，空数组是「不展示」
	if w := do(e, http.MethodPost, path, `{}`); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("没带 audience：%d %s", w.Code, w.Body)
	}
	if w := do(e, http.MethodPost, path, `{"audience":["new"],"bogus":1}`); w.Code != http.StatusBadRequest {
		t.Fatalf("多带字段：%d %s", w.Code, w.Body)
	}
	f.displayID = uuid.Nil
	if w := do(e, http.MethodPost, path, `{"audience":[]}`); w.Code != http.StatusOK || f.displayID != cid || f.audience == nil || len(f.audience) != 0 {
		t.Fatalf("空数组：%d id=%s audience=%v", w.Code, f.displayID, f.audience)
	}
	w := do(e, http.MethodPost, path, `{"audience":["new","monthly"]}`)
	if w.Code != http.StatusOK || decMap(t, w)["ok"] != true || !slices.Equal(f.audience, []string{"new", "monthly"}) {
		t.Fatalf("设展示对象：%d %s audience=%v", w.Code, w.Body, f.audience)
	}
}

func TestCouponOffersShape(t *testing.T) {
	// 没登录：401
	if w := do(newEngine(&offersSvc{}, nil), http.MethodGet, "/v1/me/coupon-offers", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("没登录：%d", w.Code)
	}

	user := uuid.New()
	plan := uuid.New()
	until := time.Date(2027, 1, 10, 16, 0, 0, 0, time.UTC)
	cap := decFixed(t, "12.50")
	f := &offersSvc{}
	e := newEngine(f, &authn.Principal{UserID: user, SessionID: "s", Audience: authn.AudiencePublic})

	// 没有可展示的券：offers 是空数组，不是 null
	got := decMap(t, do(e, http.MethodGet, "/v1/me/coupon-offers", ""))
	if list, ok := got["offers"].([]any); !ok || len(list) != 0 {
		t.Fatalf("空列表应为 []：%v", got)
	}
	if f.offersFor != user {
		t.Fatalf("按 %s 取，登录的是 %s", f.offersFor, user)
	}

	f.offers = []service.Offer{
		{
			Code: "NY2027", Name: "元旦", Face: service.Face{Kind: service.KindPercent, PercentBP: 2000},
			MaxDiscount: &cap, MinOrder: decFixed(t, "25"), PlanIDs: []uuid.UUID{plan}, ValidUntil: &until,
		},
		{Code: "BACK5", Name: "回来看看", Face: service.Face{Kind: service.KindFixed, AmountOff: decFixed(t, "5")}, PlanIDs: []uuid.UUID{}},
	}
	w := do(e, http.MethodGet, "/v1/me/coupon-offers", "")
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	list, _ := decMap(t, w)["offers"].([]any)
	if len(list) != 2 {
		t.Fatalf("offers %v", list)
	}
	ny, _ := list[0].(map[string]any)
	plans, _ := ny["applicable_plan_ids"].([]any)
	if ny["code"] != "NY2027" || ny["name"] != "元旦" || ny["discount_type"] != "percent" || ny["discount_value"] != float64(2000) ||
		ny["max_discount"] != float64(1250) || ny["min_order_amount"] != float64(2500) ||
		ny["valid_until"] != "2027-01-10T16:00:00Z" || len(plans) != 1 || plans[0] != plan.String() {
		t.Fatalf("百分比券 %v", ny)
	}
	if len(ny) != 8 {
		t.Fatalf("用户端的券只该有 8 个字段（不带用量与后台字段），实际 %d：%v", len(ny), ny)
	}
	back, _ := list[1].(map[string]any)
	backPlans, ok := back["applicable_plan_ids"].([]any)
	if back["discount_type"] != "fixed" || back["discount_value"] != float64(500) || back["min_order_amount"] != float64(0) ||
		back["max_discount"] != nil || back["valid_until"] != nil || !ok || len(backPlans) != 0 {
		t.Fatalf("定额券 %v", back)
	}
}
