package service

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestAudienceOf(t *testing.T) {
	d := decimal.RequireFromString
	monthly := func(amount string) LiveSub { return LiveSub{Monthly: true, Amount: d(amount)} }
	longer := func(amount string) LiveSub { return LiveSub{Monthly: false, Amount: d(amount)} }

	for _, tc := range []struct {
		name  string
		buyer Buyer
		min   string
		want  string
	}{
		{"没付过钱、没有套餐", Buyer{}, "25", AudienceNew},
		{"没付过钱、手里有试用套餐也算新客", Buyer{Live: []LiveSub{monthly("0")}}, "25", AudienceNew},
		{"付过钱、现在没有生效的套餐", Buyer{Paid: true}, "25", AudienceLapsed},
		{"月付 10 元，券门槛 25", Buyer{Paid: true, Live: []LiveSub{monthly("10")}}, "25", AudienceMonthly},
		{"月付 24.99 元，差一分到门槛", Buyer{Paid: true, Live: []LiveSub{monthly("24.99")}}, "25", AudienceMonthly},
		{"月付正好 25 元：已经在按门槛付", Buyer{Paid: true, Live: []LiveSub{monthly("25")}}, "25", AudienceOther},
		{"月付 105 元，券没有门槛就不看金额", Buyer{Paid: true, Live: []LiveSub{monthly("105")}}, "0", AudienceMonthly},
		{"季付 9 元：不是月付", Buyer{Paid: true, Live: []LiveSub{longer("9")}}, "25", AudienceOther},
		{"两份月付，一份 10 元一份 42 元", Buyer{Paid: true, Live: []LiveSub{monthly("10"), monthly("42")}}, "25", AudienceOther},
		{"一份月付 10 元、一份年付 5 元", Buyer{Paid: true, Live: []LiveSub{monthly("10"), longer("5")}}, "25", AudienceOther},
	} {
		if got := audienceOf(tc.buyer, d(tc.min)); got != tc.want {
			t.Errorf("%s：得到 %s，期望 %s", tc.name, got, tc.want)
		}
	}
}
