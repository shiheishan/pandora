// Package handler 是 node 模块的 HTTP 层：服务器、节点、权限组、套餐绑池的后台接口，以及节点端一键安装的公开下载。
// 节点通道不走 HTTP（gRPC，见 grpc/）。
//
// 后台不分权限（docs/architecture.md 第 9 节）：每条路由都挂 k.RequireAuth；
// 防重试的写挂 Idempotency。
package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/pkg/route"
)

var (
	_ route.Module     = (*Handler)(nil)
	_ route.RootModule = (*Handler)(nil)
)

// Handler 是 node 模块的 HTTP 入口。
type Handler struct {
	svc *service.Service
}

// New 构造 Handler。
func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

// RegisterPublic 门户：独立节点商品列表（买是 order 模块的 POST /me/node-orders）、我的独立节点与改放到另一份。
func (h *Handler) RegisterPublic(v1 *gin.RouterGroup, k route.Kit) {
	v1.GET("/me/node-shop", k.RequireAuth, h.shop)
	v1.GET("/me/node-grants", k.RequireAuth, h.myGrants)
	// 改放天然幂等（放到已在的那份不改），不挂幂等键
	v1.POST("/me/node-grants/:id/bind", k.RequireAuth, h.bindMyGrant)
}

// RegisterRoot 注册 public 根路径下的节点端一键安装（/pdnd/...）。
func (h *Handler) RegisterRoot(r gin.IRoutes) { h.registerPdndDist(r) }

// RegisterAdmin 注册后台路由，各主题在自己的文件里注册。
func (h *Handler) RegisterAdmin(v1 *gin.RouterGroup, k route.Kit) {
	h.registerInventory(v1, k)
	h.registerPools(v1, k)
	h.registerIdentity(v1, k)
	h.registerMetrics(v1, k)
	h.registerRouting(v1, k)
	h.registerDevices(v1, k)
	h.registerTrafficHistory(v1, k)
	h.registerXB(v1, k)
	h.registerDefense(v1, k)
	h.registerGrants(v1, k)
	h.registerProducts(v1, k)
}
