package handler

import (
	"encoding/json"
	"strings"
	"testing"
)

// 改分销商的 discount_bp 有三种：不传不改、null 改回统一折扣、整数是专属折扣。解码口径同 httpx.BindJSON（encoding/json）。
func TestUpdateResellerDiscountShapes(t *testing.T) {
	decode := func(body string) updateResellerRequest {
		t.Helper()
		var r updateResellerRequest
		dec := json.NewDecoder(strings.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&r); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		return r
	}
	if d, err := decode(`{"note":"x"}`).discountUpdate(); err != nil || d != nil {
		t.Fatalf("不传应为不改，got %+v %v", d, err)
	}
	if d, err := decode(`{"discount_bp":null}`).discountUpdate(); err != nil || d == nil || d.BP != nil {
		t.Fatalf("null 应为改回统一，got %+v %v", d, err)
	}
	if d, err := decode(`{"discount_bp":3000}`).discountUpdate(); err != nil || d == nil || d.BP == nil || *d.BP != 3000 {
		t.Fatalf("整数应为专属折扣，got %+v %v", d, err)
	}
	for _, bad := range []string{`{"discount_bp":"30"}`, `{"discount_bp":30.5}`} {
		if _, err := decode(bad).discountUpdate(); err == nil {
			t.Fatalf("%s 应拒绝", bad)
		}
	}
}
