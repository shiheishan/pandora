package kernel

import "github.com/aegispanel/nodeagent/core"

// limiterSharer 由带按用户限速的适配器实现：NativeCore 装入站时把同一面板共用的
// 限速器交给它，用户同时连同一节点的多个入站也只有一个令牌桶（core/ratelimit.go）。
type limiterSharer interface {
	ShareLimiters(*core.SpeedLimiters)
}

// tagScope 取入站 tag 的面板作用域：多面板时 tag 是 core.TagScopePrefix 的「8 位十六进制 + /」
// 前缀，单面板没有前缀（返回空串，同样共用一份）。不同面板的用户 ID 会重复，所以必须分开。
func tagScope(tag string) string {
	if len(tag) < 9 || tag[8] != '/' {
		return ""
	}
	for _, r := range tag[:8] {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return ""
		}
	}
	return tag[:9]
}

// shareLimiters 把本面板作用域的共用限速器交给适配器；适配器没有限速能力时什么也不做。
func (c *NativeCore) shareLimiters(adapter Adapter, tag string) {
	s, ok := adapter.(limiterSharer)
	if !ok {
		return
	}
	scope := tagScope(tag)
	c.mu.Lock()
	if c.limiters == nil {
		c.limiters = make(map[string]*core.SpeedLimiters)
	}
	l := c.limiters[scope]
	if l == nil {
		l = &core.SpeedLimiters{}
		c.limiters[scope] = l
	}
	c.mu.Unlock()
	s.ShareLimiters(l)
}
