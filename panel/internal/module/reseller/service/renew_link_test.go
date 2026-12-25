package service

import (
	"strings"
	"testing"
)

func TestNormalizeRenewURL(t *testing.T) {
	ok := map[string]string{
		"": "", "  ": "",
		"https://shop.example.com":                      "https://shop.example.com",
		" https://Shop.Example.COM/Buy?gid=5&x=1#a ":    "https://shop.example.com/Buy?gid=5&x=1#a",
		"https://shop.example.com:8443/#/renew":         "https://shop.example.com:8443/#/renew",
		"HTTP://Shop.example.com/buy?gid=5":             "http://shop.example.com/buy?gid=5",
		"https://shop.example.com/续费":                   "https://shop.example.com/%E7%BB%AD%E8%B4%B9",
		"https://a.example/" + strings.Repeat("a", 482): "https://a.example/" + strings.Repeat("a", 482), // 正好 500
	}
	for in, want := range ok {
		if got, problem := normalizeRenewURL(in); problem != "" || got != want {
			t.Errorf("%q 应收成 %q，得到 %q（%s）", in, want, got, problem)
		}
	}
	bad := []string{
		"ftp://shop.example.com/", "http://", "http:shop.example.com", "http://localhost/x", "http://203.0.113.7/x", "http://user:pw@shop.example.com/", "shop.example.com", "//shop.example.com", "javascript:alert(1)", "data:text/html,x",
		"https:shop.example.com", "https://", "https:///x", "https://localhost/x", "https://203.0.113.7/x", "https://[2001:db8::1]/x", "https://shop..com/",
		"https://user:pw@shop.example.com/", "https://shop.example.com@evil.example/", "https://shop.example.com/a b", "https://shop.example.com/\nx",
		`https://shop.example.com/"onclick=`, "https://shop.example.com/<x>", `https://shop.example.com\@evil.example/`,
		"https://a.example/" + strings.Repeat("a", 483),
		"https://a.example/" + strings.Repeat("续", 60), // 原文不到 500，编码后超
	}
	for _, in := range bad {
		if got, problem := normalizeRenewURL(in); problem == "" {
			t.Errorf("%q 应拒绝，得到 %q", in, got)
		}
	}
}
