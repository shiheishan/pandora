package service

import (
	"context"
	"encoding/json"
	"testing"
)

// 缺省关、保留 3 天；关着时生效天数是 0。
func TestRenewalPriceDefaults(t *testing.T) {
	s := newPurchaseService(&kvStore{kv: map[string]json.RawMessage{}}, &auditLog{})
	v, err := s.RenewalPrice(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v.KeepPrice || v.KeepDays != 3 || v.ActiveKeepDays() != 0 {
		t.Fatalf("缺省：%+v（生效 %d 天）", v, v.ActiveKeepDays())
	}
}

// 写入后读回、审计只记改了的键；没变不写审计；天数超界按字段报错；库里的坏值按缺省。
func TestSetRenewalPrice(t *testing.T) {
	ctx := context.Background()
	st := &kvStore{kv: map[string]json.RawMessage{}}
	al := &auditLog{}
	s := newPurchaseService(st, al)

	if err := s.SetRenewalPrice(ctx, RenewalPrice{KeepPrice: true, KeepDays: 3}); err != nil {
		t.Fatal(err)
	}
	v, err := s.RenewalPrice(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !v.KeepPrice || v.KeepDays != 3 || v.ActiveKeepDays() != 3 {
		t.Fatalf("读回：%+v", v)
	}
	if len(al.entries) != 1 || al.entries[0].action != auditRenewalPriceChanged {
		t.Fatalf("应有一条审计：%+v", al.entries)
	}
	if after := al.entries[0].data["after"].(map[string]any); len(after) != 1 || after[keyRenewalKeepPrice] != true {
		t.Fatalf("审计只记改了的开关：%+v", after)
	}
	if err := s.SetRenewalPrice(ctx, RenewalPrice{KeepPrice: true, KeepDays: 3}); err != nil || len(al.entries) != 1 {
		t.Fatalf("没变不该再写审计：%v %d", err, len(al.entries))
	}
	assertFieldValidation(t, s.SetRenewalPrice(ctx, RenewalPrice{KeepPrice: true, KeepDays: 0}), "keep_days")
	assertFieldValidation(t, s.SetRenewalPrice(ctx, RenewalPrice{KeepPrice: true, KeepDays: 31}), "keep_days")

	st.kv[keyRenewalKeepDays] = json.RawMessage(`99`)
	st.kv[keyRenewalKeepPrice] = json.RawMessage(`"yes"`)
	if v, err := s.RenewalPrice(ctx); err != nil || v.KeepPrice || v.KeepDays != 3 {
		t.Fatalf("坏值应按缺省：%+v %v", v, err)
	}
}
