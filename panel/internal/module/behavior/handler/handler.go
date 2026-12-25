// Package handler 是 behavior 模块的 HTTP 层：用户端的站内行为上报口 POST /v1/behavior。
//
// 不要求登录（落地、首页、登录页、注册页也要记）：带了登录令牌的由 public 引擎的 Authenticate 认出账号，没带的按匿名访客记。
// 限流用应用自己的 Redis 限流，Redis 不可用时拒绝（严格模式）：这个口直接写库，宁可丢几条也不让它没有上限。
package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/aegispanel/aegis/internal/module/behavior/service"
	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/aegispanel/aegis/internal/pkg/ratelimit"
	"github.com/aegispanel/aegis/internal/pkg/route"
)

// 上报体上限：一批最多 40 个事件（recordRequest 的 binding），每个一百来字节。
const maxBodyBytes = 16 << 10

// 限流。浏览器攒一小批再发（打开页面两秒后发头一批，之后约 10 秒一次，离开页面时再发一次），正常一个人每分钟几次、一天几十次。
const (
	perWhoPerMin = 20   // 每个账号（没登录的按 IP）每分钟
	perWhoPerDay = 600  // 每个账号（没登录的按 IP）每天
	anonPerMin   = 120  // 全站没登录的上报每分钟：不要账号就能发，单独封顶
	allPerMin    = 1200 // 全站每分钟
)

// Recorder 是 handler 用到的 service 方法；*service.Service 实现它。
type Recorder interface {
	Record(ctx context.Context, b service.Batch) (service.Outcome, error)
}

var _ Recorder = (*service.Service)(nil)
var _ route.Module = (*Handler)(nil)

// Handler 是 behavior 模块的 HTTP 入口。
type Handler struct {
	svc Recorder
	lim *ratelimit.Limiter
}

// New 构造 Handler；lim 为 nil 时（单测）不限流。
func New(svc Recorder, lim *ratelimit.Limiter) *Handler {
	return &Handler{svc: svc, lim: lim}
}

// eventRequest 是上报里的一个事件。长度上限只为挡超大请求，各项合不合规由 service 按事件清单核。
type eventRequest struct {
	Kind  string `json:"kind" binding:"required,max=32"`
	Code  string `json:"code" binding:"max=48"`
	Plan  string `json:"plan" binding:"max=36"`
	Sub   string `json:"sub" binding:"max=36"`
	Order string `json:"order" binding:"max=36"`
	Value *int   `json:"value"`
	// Ago 是事件发生到这次上报隔了多少毫秒
	Ago int64 `json:"ago" binding:"min=0"`
}

// recordRequest 是一次上报的请求体。
type recordRequest struct {
	Visitor string         `json:"visitor" binding:"required,max=36"`
	Events  []eventRequest `json:"events" binding:"required,min=1,max=40,dive"`
}

// recordResponse 是上报的结果：recording 为 false 表示记录没开，浏览器这次访问里不用再报；accepted 是记下的事件数。
type recordResponse struct {
	Recording bool `json:"recording"`
	Accepted  int  `json:"accepted"`
}

// RegisterPublic 注册用户端的上报口。
func (h *Handler) RegisterPublic(v1 *gin.RouterGroup, _ route.Kit) {
	v1.POST("/behavior", h.limit(), h.record)
}

// RegisterAdmin 后台没有路由：后台自己的操作不记。
func (h *Handler) RegisterAdmin(*gin.RouterGroup, route.Kit) {}

// byWho 是限流键：登录着的按账号，没登录的按 IP（很多用户经同一个节点出口访问面板，登录后不能再按 IP 算在一起）。
func byWho(c *gin.Context) (string, bool) {
	if p, ok := authn.FromGin(c); ok {
		return "u:" + p.UserID.String(), true
	}
	ip, ok := ratelimit.ByIP(c)
	return "ip:" + ip, ok
}

// anonymousOnly 只给没登录的请求计数。
func anonymousOnly(c *gin.Context) (string, bool) {
	_, signedIn := authn.FromGin(c)
	return "all", !signedIn
}

func everyone(*gin.Context) (string, bool) { return "all", true }

// limit 依次按「谁」每分钟、「谁」每天、全站匿名每分钟、全站每分钟计数；间隔在前、总次数在后。
func (h *Handler) limit() gin.HandlerFunc {
	if h.lim == nil {
		return func(c *gin.Context) { c.Next() }
	}
	return h.lim.Middleware(
		ratelimit.Dimension{Rule: ratelimit.PerMinute("behavior_who", perWhoPerMin).StrictMode(), Key: byWho},
		ratelimit.Dimension{Rule: ratelimit.FixedWindow("behavior_who_day", perWhoPerDay, 24*time.Hour).StrictMode(), Key: byWho},
		ratelimit.Dimension{Rule: ratelimit.FixedWindow("behavior_anon", anonPerMin, time.Minute).StrictMode(), Key: anonymousOnly},
		ratelimit.Dimension{Rule: ratelimit.FixedWindow("behavior_all", allPerMin, time.Minute).StrictMode(), Key: everyone},
	)
}

// record 处理 POST /v1/behavior：记一批事件，回 200 与 {recording, accepted}。
func (h *Handler) record(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	var req recordRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	batch := service.Batch{Visitor: req.Visitor, Events: make([]service.Incoming, len(req.Events))}
	for i, e := range req.Events {
		batch.Events[i] = service.Incoming{
			Kind: e.Kind, Code: e.Code, Plan: e.Plan, Subscription: e.Sub, Order: e.Order, Value: e.Value, AgoMs: e.Ago,
		}
	}
	out, err := h.svc.Record(c.Request.Context(), batch)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, recordResponse{Recording: out.Recording, Accepted: out.Accepted})
}
