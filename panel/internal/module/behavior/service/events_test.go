package service

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	testSub   = "0193e1a0-0000-7000-8000-00000000000a"
	testPlan  = "0193e1a0-0000-7000-8000-00000000000b"
	testOrder = "0193e1a0-0000-7000-8000-00000000000c"
)

func intp(v int) *int { return &v }

func strOf(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func idOf(p *uuid.UUID) string {
	if p == nil {
		return ""
	}
	return p.String()
}

func TestClean(t *testing.T) {
	cases := []struct {
		name string
		in   Incoming
		ok   bool
		code string // "<nil>" 表示不带代号
		// 留下来的三种编号与数值（空串、-1 表示没有）
		plan, sub, order string
		value            int
	}{
		{name: "落地带渠道标记", in: Incoming{Kind: KindLanding, Code: "m-recall-0101"}, ok: true, code: "m-recall-0101", value: -1},
		{name: "落地的标记去空白、转小写", in: Incoming{Kind: KindLanding, Code: "  N-Renew "}, ok: true, code: "n-renew", value: -1},
		{name: "落地没带标记也记", in: Incoming{Kind: KindLanding}, ok: true, code: "<nil>", value: -1},
		{name: "落地的标记不合规：只丢标记", in: Incoming{Kind: KindLanding, Code: "<script>"}, ok: true, code: "<nil>", value: -1},
		{name: "落地的标记超过 32 个字符：只丢标记", in: Incoming{Kind: KindLanding, Code: strings.Repeat("a", 33)}, ok: true, code: "<nil>", value: -1},
		{name: "落地的标记是 IPv4 地址：只丢标记", in: Incoming{Kind: KindLanding, Code: "203.0.113.7"}, ok: true, code: "<nil>", value: -1},
		{name: "落地的标记是 32 位十六进制（哈希、旧订阅令牌的样子）：只丢标记", in: Incoming{Kind: KindLanding, Code: "5D41402ABC4B2A76B9719D911017C592"}, ok: true, code: "<nil>", value: -1},
		{name: "三段数字不是地址：照记", in: Incoming{Kind: KindLanding, Code: "1.2.3"}, ok: true, code: "1.2.3", value: -1},
		{name: "四段里有一段超过三位不是地址：照记", in: Incoming{Kind: KindLanding, Code: "2026.12.24.1"}, ok: true, code: "2026.12.24.1", value: -1},
		{name: "31 位十六进制照记", in: Incoming{Kind: KindLanding, Code: strings.Repeat("a", 31)}, ok: true, code: strings.Repeat("a", 31), value: -1},
		{name: "32 位里有十六进制以外的字符照记", in: Incoming{Kind: KindLanding, Code: "m-" + strings.Repeat("0", 30)}, ok: true, code: "m-" + strings.Repeat("0", 30), value: -1},
		{name: "落地带邀请码", in: Incoming{Kind: KindLanding, Value: intp(1)}, ok: true, code: "<nil>", value: 1},
		{name: "落地的数值只认 1", in: Incoming{Kind: KindLanding, Value: intp(7)}, ok: true, code: "<nil>", value: -1},
		{name: "落地不收编号", in: Incoming{Kind: KindLanding, Subscription: testSub, Order: testOrder}, ok: true, code: "<nil>", value: -1},
		{name: "页面访问", in: Incoming{Kind: KindPageView, Code: "plans"}, ok: true, code: "plans", value: -1},
		{name: "续费确认页带那份订阅", in: Incoming{Kind: KindPageView, Code: "checkout.renew", Subscription: testSub}, ok: true, code: "checkout.renew", sub: testSub, value: -1},
		{name: "换套餐带订阅与套餐", in: Incoming{Kind: KindPageView, Code: "checkout.change", Subscription: testSub, Plan: testPlan}, ok: true, code: "checkout.change", sub: testSub, plan: testPlan, value: -1},
		{name: "付款页带订单", in: Incoming{Kind: KindPageView, Code: "checkout.pay", Order: testOrder}, ok: true, code: "checkout.pay", order: testOrder, value: -1},
		{name: "编号不是 uuid：只丢编号", in: Incoming{Kind: KindPageView, Code: "checkout.renew", Subscription: "sub_1"}, ok: true, code: "checkout.renew", value: -1},
		{name: "全零的编号当没有", in: Incoming{Kind: KindPageView, Code: "orders", Order: uuid.Nil.String()}, ok: true, code: "orders", value: -1},
		{name: "页面访问不收数值", in: Incoming{Kind: KindPageView, Code: "subs", Value: intp(1)}, ok: true, code: "subs", value: -1},
		{name: "页面代号不在清单里：整个不记", in: Incoming{Kind: KindPageView, Code: "admin"}, ok: false},
		{name: "页面访问没有代号：整个不记", in: Incoming{Kind: KindPageView}, ok: false},
		{name: "地址原文当不了页面代号", in: Incoming{Kind: KindPageView, Code: "#/quick-login/abc"}, ok: false},
		{name: "种类不认识：整个不记", in: Incoming{Kind: "click", Code: "subs"}, ok: false},
		{name: "种类为空：整个不记", in: Incoming{Code: "subs"}, ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, ok := clean(tc.in)
			if ok != tc.ok {
				t.Fatalf("ok=%v want %v", ok, tc.ok)
			}
			if !ok {
				return
			}
			value := -1
			if e.Value != nil {
				value = *e.Value
			}
			if e.Kind != tc.in.Kind || strOf(e.Code) != tc.code || idOf(e.PlanID) != tc.plan || idOf(e.SubscriptionID) != tc.sub ||
				idOf(e.OrderID) != tc.order || value != tc.value {
				t.Fatalf("得到 kind=%s code=%s plan=%s sub=%s order=%s value=%d", e.Kind, strOf(e.Code), idOf(e.PlanID), idOf(e.SubscriptionID), idOf(e.OrderID), value)
			}
		})
	}
}

// 清单里的每个页面代号都要过得了库里 code 的 CHECK（迁移 00250），否则落库时整批失败。
func TestPagesFitTheColumn(t *testing.T) {
	codeRe := regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,47}$`)
	for _, p := range Pages {
		if !codeRe.MatchString(p) {
			t.Errorf("页面代号 %q 过不了 behavior_events.code 的 CHECK", p)
		}
		if _, ok := clean(Incoming{Kind: KindPageView, Code: p}); !ok {
			t.Errorf("清单里的页面代号 %q 没被收下", p)
		}
	}
}

func TestAgoOf(t *testing.T) {
	cases := []struct {
		ms   int64
		want time.Duration
	}{
		{ms: 0, want: 0},
		{ms: 1500, want: 1500 * time.Millisecond},
		{ms: -5, want: 0},                               // 浏览器的钟往回拨过
		{ms: time.Hour.Milliseconds(), want: time.Hour}, // 正好一小时
		{ms: 86_400_000, want: time.Hour},               // 攒了一天才报上来的按上限记
		{ms: 1 << 62, want: time.Hour},                  // 乱填的大数不溢出
	}
	for _, tc := range cases {
		if got := agoOf(tc.ms); got != tc.want {
			t.Errorf("agoOf(%d)=%v want %v", tc.ms, got, tc.want)
		}
	}
}

func TestDeviceOf(t *testing.T) {
	cases := []struct {
		name, ua, want string
	}{
		{"没有 UA", "", "none"},
		{"只有空白", "   ", "none"},
		{"安卓微信内置浏览器", "Mozilla/5.0 (Linux; Android 14; 23049RAD8C Build/UKQ1) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/126.0.0.0 Mobile Safari/537.36 MicroMessenger/8.0.50.2701(0x28003253) NetType/WIFI Language/zh_CN", "android.wechat"},
		{"苹果 QQ 内置浏览器", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 QQ/9.0.60.620 V1_IPH_SQ_9.0.60_1_APP_A Pixel/1179", "ios.qq-app"},
		{"苹果 Safari", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1", "ios.safari"},
		{"Windows Chrome", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", "windows.chrome"},
		{"Windows 360", "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/108.0.0.0 Safari/537.36 QIHU 360SE", "windows.360"},
		{"认不出的", "SomethingNew/1.0", "other.other"},
		{"搜索引擎爬虫", "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", "bot"},
		{"手机样子的爬虫", "Mozilla/5.0 (Linux; Android 6.0.1; Nexus 5X Build/MMB29P) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", "bot"},
		{"国内爬虫", "Mozilla/5.0 (Linux; Android 5.0) AppleWebKit/537.36 (KHTML, like Gecko) Mobile Safari/537.36 (compatible; Bytespider; spider-feedback@bytedance.com)", "bot"},
		{"无头浏览器", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/131.0.0.0 Safari/537.36", "bot"},
		{"脚本", "curl/8.5.0", "bot"},
		{"脚本库", "python-requests/2.32.3", "bot"},
		// 机型名里带 bot 的真手机不能算成机器
		{"机型叫 CUBOT 的手机", "Mozilla/5.0 (Linux; Android 11; CUBOT NOTE 20 PRO) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36", "android.chrome"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := deviceOf(tc.ua)
			if got != tc.want {
				t.Fatalf("deviceOf=%q want %q", got, tc.want)
			}
			if !deviceRe.MatchString(got) {
				t.Fatalf("%q 过不了 behavior_events.device 的 CHECK", got)
			}
		})
	}
}

// TestEventsMatchFrontend 核对事件清单的前后端两份：Go 的 Kind* 常量与 Pages，对前端
// panel/frontend/src/customer/track/events.ts 的 KINDS 与 PAGES。差一个都红：前端报了后端不认的事件会被悄悄丢掉。
func TestEventsMatchFrontend(t *testing.T) {
	goSrc, err := os.ReadFile("events.go")
	if err != nil {
		t.Fatal(err)
	}
	var goKinds []string
	for _, m := range regexp.MustCompile(`(?m)^\s*Kind\w+\s*=\s*"([^"]+)"`).FindAllSubmatch(goSrc, -1) {
		goKinds = append(goKinds, string(m[1]))
	}
	if len(goKinds) == 0 {
		t.Fatal("events.go 里解析不出 Kind* 常量（格式变了就改这里的解析）")
	}
	for _, k := range goKinds {
		// 每个常量都要真的在 clean 里有规则；给一个哪种事件都合规的输入
		if _, ok := clean(Incoming{Kind: k, Code: Pages[0]}); !ok {
			t.Errorf("种类 %q 有常量，clean 却不收", k)
		}
	}

	tsSrc, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "frontend", "src", "customer", "track", "events.ts"))
	if err != nil {
		t.Fatal(err)
	}
	list := func(name string) []string {
		block := regexp.MustCompile(`(?s)export const ` + name + ` = \[(.*?)\] as const`).FindSubmatch(tsSrc)
		if block == nil {
			t.Fatalf("events.ts 里找不到 %s（格式变了就改这里的解析）", name)
		}
		var out []string
		for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(block[1], -1) {
			out = append(out, string(m[1]))
		}
		return out
	}
	if ts := list("KINDS"); !slices.Equal(goKinds, ts) {
		t.Errorf("事件种类两边不一致\nGo: %v\nTS: %v", goKinds, ts)
	}
	if ts := list("PAGES"); !slices.Equal(Pages, ts) {
		t.Errorf("页面代号两边不一致（要同序）\nGo: %v\nTS: %v", Pages, ts)
	}
}
