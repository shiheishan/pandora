package service

import (
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/behavior/model"
	clientlogsvc "github.com/aegispanel/aegis/internal/module/clientlog/service"
)

// 事件种类。库里 kind 只核形状，这里是唯一的清单；前端 customer/track/events.ts 的 KINDS 同名同值（守卫 TestEventsMatchFrontend）。
// 加一种事件：这里加常量与 clean 里的规则，前端加同名的种类，规则文件 module-behavior.md 的事件表补一行。
const (
	// KindLanding 是一次落地：浏览器打开用户端的那一下，每加载一次页面记一次（刷新也算）。code 是链接上的渠道标记（?from=，没带为空；
	// 样子不对或像地址、令牌的只丢标记，见 identRe），value 为 1 表示链接带着邀请码（?invite=）。
	KindLanding = "landing"
	// KindPageView 是看了一个页面：code 是页面代号（Pages）。确认页带上那份订阅（续费、叠加、重置、加油包、换套餐）
	// 与那个套餐（新购、换套餐），付款页、完成页、订单详情带上订单。
	KindPageView = "page_view"
)

// Pages 是页面代号的全集，与前端 customer/track/events.ts 的 PAGES 同序同值。
// 没登录时只有 home（首页）、login、register、reason（召回信里的没续原因页）；checkout.* 是确认页按操作分的。
var Pages = []string{
	"home", "login", "register", "reason",
	"subs", "plans",
	"checkout.new", "checkout.plan", "checkout.renew", "checkout.change", "checkout.stack", "checkout.reset", "checkout.boost",
	"checkout.node", "checkout.none", "checkout.pay", "checkout.done",
	"orders", "wallet", "referral", "reseller", "tickets", "messages", "help", "account", "me",
}

var pageSet = func() map[string]bool {
	m := make(map[string]bool, len(Pages))
	for _, p := range Pages {
		m[p] = true
	}
	return m
}()

// channelRe 是渠道标记的样子，与注册来源同一条（identity 的 signupChannelRe、前端 landing.ts 的 CHANNEL_RE）。
var channelRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,31}$`)

// identRe 是过得了 channelRe、却不当标记记的两种样子：IPv4 地址，和 32 位十六进制（哈希、去掉横线的 uuid、从 Xboard
// 迁入的订阅令牌都长这样）。标记是渠道的名字；这两种是某台机器、某个人或某份凭据的编号，表里不存。
// 只在后端核：浏览器不可信，前端照样把地址栏里的值报上来。
var identRe = regexp.MustCompile(`^(?:[0-9]{1,3}(?:\.[0-9]{1,3}){3}|[0-9a-f]{32})$`)

// maxAgo 是事件发生到报上来最多隔多久：浏览器攒一小批再发，正常是几秒到几十秒；更久的按这个上限记。
const maxAgo = time.Hour

// Incoming 是浏览器报上来的一个事件，字段都未经信任。
type Incoming struct {
	Kind string
	Code string
	// Plan、Subscription、Order 是 uuid 文本，没有为空串
	Plan         string
	Subscription string
	Order        string
	Value        *int
	// AgoMs 是事件发生到这次上报隔了多少毫秒（浏览器同一只钟上的差，不受它的钟准不准影响）
	AgoMs int64
}

// clean 把一个上报事件核成要落库的一行（At、访客、账号、设备由调用方填）；种类不认识、必填项不合规的返回 false，整个事件不记。
// 可有可无的一项不合规时只丢那一项：这些是参考数据，不为一个坏字段丢掉整批。
func clean(in Incoming) (model.Event, bool) {
	e := model.Event{Kind: in.Kind}
	code := strings.ToLower(strings.TrimSpace(in.Code))
	switch in.Kind {
	case KindLanding:
		if channelRe.MatchString(code) && !identRe.MatchString(code) {
			e.Code = &code
		}
		if in.Value != nil && *in.Value == 1 {
			one := 1
			e.Value = &one
		}
	case KindPageView:
		if !pageSet[code] {
			return model.Event{}, false
		}
		e.Code = &code
		e.PlanID = optionalID(in.Plan)
		e.SubscriptionID = optionalID(in.Subscription)
		e.OrderID = optionalID(in.Order)
	default:
		return model.Event{}, false
	}
	return e, true
}

// optionalID 解析可有可无的 uuid；空串、格式不对、全零都当没有。
func optionalID(s string) *uuid.UUID {
	if s == "" {
		return nil
	}
	id, err := uuid.Parse(s)
	if err != nil || id == uuid.Nil {
		return nil
	}
	return &id
}

// agoOf 把上报的间隔（毫秒）夹在 [0, maxAgo]。
func agoOf(ms int64) time.Duration {
	return time.Duration(min(max(ms, 0), maxAgo.Milliseconds())) * time.Millisecond
}

// botRe 认自报是机器的 UA：名字以 bot、spider、crawler 结尾后面跟版本号或分号（Googlebot/2.1、Bytespider;、PetalBot;），
// 无头浏览器，以及常见的脚本客户端。只看后面紧跟的符号，免得把机型名里带 bot 的手机（CUBOT NOTE 20）算进去。
var botRe = regexp.MustCompile(`(?i)(?:bot|spider|crawler)(?:/[0-9]|;)|headlesschrome|lighthouse|bingpreview|facebookexternalhit|` +
	`python-requests|python-urllib|go-http-client|scrapy|curl/|wget/`)

// deviceRe 是设备类别的样子，与库里 behavior_events.device 的 CHECK 同一条。
var deviceRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,31}$`)

// deviceOf 把 UA 归成设备类别：「系统.浏览器家族」（如 android.wechat、ios.safari、windows.chrome），自报是机器的记 bot，
// 没有 UA 记 none。只留这一类别，UA 原文不存。归出来的不合库里的样子时（clientlog 以后加了带别的字符的家族名）记 other，
// 不让一个新名字挡住整批落库。
func deviceOf(ua string) string {
	if strings.TrimSpace(ua) == "" {
		return "none"
	}
	if botRe.MatchString(ua) {
		return "bot"
	}
	b := clientlogsvc.ClassifyBrowser(ua)
	if d := b.OS + "." + b.Family; deviceRe.MatchString(d) {
		return d
	}
	return "other"
}
