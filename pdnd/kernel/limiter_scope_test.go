package kernel

import (
	"testing"

	"github.com/aegispanel/nodeagent/core"
)

func TestTagScope(t *testing.T) {
	cases := map[string]string{
		"":                             "",
		"plain-tag":                    "",
		"abcd1234/node-1":              "abcd1234/",
		"ABCD1234/node-1":              "",
		"abcd123/node-1":               "",
		"abcd12345/node-1":             "",
		"abcd1234/a/b":                 "abcd1234/",
		core.TagScopePrefix("x") + "t": core.TagScopePrefix("x"),
	}
	for tag, want := range cases {
		if got := tagScope(tag); got != want {
			t.Errorf("tagScope(%q)=%q want %q", tag, got, want)
		}
	}
}

// 同一面板的两个入站共用一个限速桶；不同面板（用户 ID 可能重复）各有各的。
func TestNativeCoreSharesLimitersPerPanel(t *testing.T) {
	c := &NativeCore{}
	mk := func(tag string) *ss2022Adapter {
		a := &ss2022Adapter{}
		c.shareLimiters(a, tag)
		return a
	}
	p1, p2 := core.TagScopePrefix("panel-a"), core.TagScopePrefix("panel-b")
	a1, a2, b1 := mk(p1+"in1"), mk(p1+"in2"), mk(p2+"in1")
	u := core.User{ID: 5, SpeedLimit: 1000}
	if a1.limiters.For(u) == nil || a1.limiters.For(u) != a2.limiters.For(u) {
		t.Fatal("同一面板两个入站应共用一个桶")
	}
	if a1.limiters.For(u) == b1.limiters.For(u) {
		t.Fatal("不同面板同 ID 用户不能共用桶")
	}
}
