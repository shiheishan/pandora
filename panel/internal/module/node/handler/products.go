package handler

// 独立节点商品的接口：后台管理（上架、改价、下架）与门户商品列表（V-84 二期）。金额一律是分。

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/aegispanel/aegis/internal/pkg/money"
	"github.com/aegispanel/aegis/internal/pkg/route"
)

type productPriceResponse struct {
	ID            string `json:"id"`
	Interval      string `json:"interval"`
	IntervalCount int    `json:"interval_count"`
	Amount        int64  `json:"amount"`
	Status        string `json:"status"`
}

type productResponse struct {
	PlanID           *uuid.UUID             `json:"plan_id"`
	ID               string                 `json:"id"`
	NodeID           string                 `json:"node_id"`
	NodeName         string                 `json:"node_name"`
	NodeLive         bool                   `json:"node_live"`
	Name             string                 `json:"name"`
	Description      string                 `json:"description"`
	Status           string                 `json:"status"`
	AllowNewPurchase bool                   `json:"allow_new_purchase"`
	AllowRenewal     bool                   `json:"allow_renewal"`
	SortOrder        int                    `json:"sort_order"`
	RowVersion       int64                  `json:"row_version"`
	CreatedAt        time.Time              `json:"created_at"`
	Prices           []productPriceResponse `json:"prices"`
}

type productListResponse struct {
	Products []productResponse `json:"products"`
}

type priceRequest struct {
	Interval      string `json:"interval"`
	IntervalCount int    `json:"interval_count"`
	Amount        int64  `json:"amount"`
}

type productCreateRequest struct {
	PlanID           string         `json:"plan_id"`
	NodeID           string         `json:"node_id"`
	Name             string         `json:"name"`
	Description      string         `json:"description"`
	AllowNewPurchase *bool          `json:"allow_new_purchase"`
	AllowRenewal     *bool          `json:"allow_renewal"`
	SortOrder        int            `json:"sort_order"`
	Prices           []priceRequest `json:"prices"`
}

type productPatchRequest struct {
	RowVersion       int64           `json:"row_version"`
	Name             *string         `json:"name"`
	Description      *string         `json:"description"`
	AllowNewPurchase *bool           `json:"allow_new_purchase"`
	AllowRenewal     *bool           `json:"allow_renewal"`
	SortOrder        *int            `json:"sort_order"`
	Prices           *[]priceRequest `json:"prices"`
}

type productArchiveRequest struct {
	RowVersion int64 `json:"row_version"`
}

func priceInputs(in []priceRequest) []service.PriceInput {
	out := make([]service.PriceInput, len(in))
	for i, p := range in {
		out[i] = service.PriceInput{Interval: p.Interval, IntervalCount: p.IntervalCount, Amount: money.FromCents(p.Amount)}
	}
	return out
}

func productFrom(p service.Product) (productResponse, error) {
	out := productResponse{
		ID: p.ID.String(), PlanID: p.PlanID, NodeID: p.NodeID.String(), NodeName: p.NodeName, NodeLive: p.NodeLive, Name: p.Name,
		Description: p.Description, Status: p.Status, AllowNewPurchase: p.AllowNew, AllowRenewal: p.AllowRenewal,
		SortOrder: p.SortOrder, RowVersion: p.RowVersion, CreatedAt: p.CreatedAt, Prices: make([]productPriceResponse, len(p.Prices)),
	}
	for i, pr := range p.Prices {
		cents, err := money.ToCents(pr.Amount)
		if err != nil {
			return productResponse{}, errs.Wrap(errs.Internal, err)
		}
		out.Prices[i] = productPriceResponse{ID: pr.ID.String(), Interval: pr.Interval, IntervalCount: pr.IntervalCount, Amount: cents, Status: pr.Status}
	}
	return out, nil
}

func (h *Handler) listProducts(c *gin.Context) {
	list, err := h.svc.ListProducts(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := productListResponse{Products: make([]productResponse, 0, len(list))}
	for _, p := range list {
		r, err := productFrom(p)
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		out.Products = append(out.Products, r)
	}
	httpx.OK(c, out)
}

func (h *Handler) createProduct(c *gin.Context) {
	var req productCreateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	planID, err := nodeParseRequiredID("plan_id", req.PlanID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	nodeID, err := uuid.Parse(req.NodeID)
	if err != nil {
		httpx.Fail(c, errs.Invalid(map[string]string{"node_id": "请选一个节点"}))
		return
	}
	allowNew, allowRenew := true, true
	if req.AllowNewPurchase != nil {
		allowNew = *req.AllowNewPurchase
	}
	if req.AllowRenewal != nil {
		allowRenew = *req.AllowRenewal
	}
	p, err := h.svc.CreateProduct(c.Request.Context(), service.ProductInput{
		PlanID: planID, NodeID: nodeID, Name: req.Name, Description: req.Description, AllowNew: allowNew, AllowRenewal: allowRenew,
		SortOrder: req.SortOrder, Prices: priceInputs(req.Prices),
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	r, err := productFrom(p)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.Created(c, r)
}

func (h *Handler) patchProduct(c *gin.Context) {
	id, err := poolPathID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req productPatchRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	patch := service.ProductPatch{
		RowVersion: req.RowVersion, Name: req.Name, Description: req.Description,
		AllowNew: req.AllowNewPurchase, AllowRenewal: req.AllowRenewal, SortOrder: req.SortOrder,
	}
	if req.Prices != nil {
		in := priceInputs(*req.Prices)
		patch.Prices = &in
	}
	p, err := h.svc.UpdateProduct(c.Request.Context(), id, patch)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	r, err := productFrom(p)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, r)
}

func (h *Handler) archiveProduct(c *gin.Context) {
	id, err := poolPathID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req productArchiveRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	p, err := h.svc.ArchiveProduct(c.Request.Context(), id, req.RowVersion)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	r, err := productFrom(p)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, r)
}

// ---------------------------------------------------------------------------
// 门户：商品列表（只给用户该看的：名称、说明、在售价格、自己当前的持有情况；不回节点名与地址）
// ---------------------------------------------------------------------------

type shopPriceResponse struct {
	ID            string `json:"id"`
	Interval      string `json:"interval"`
	IntervalCount int    `json:"interval_count"`
	Amount        int64  `json:"amount"`
}

type shopItemResponse struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Prices      []shopPriceResponse `json:"prices"`
	// Held 为真表示此刻持有；HeldUntil 为空且 Held 为真是长期有效（后台赠的）
	Held      bool       `json:"held"`
	HeldUntil *time.Time `json:"held_until"`
	CanBuy    bool       `json:"can_buy"`
	CanRenew  bool       `json:"can_renew"`
	// BoundSubscriptionID 是持有时节点放在哪一份；BindTargets 是新买时能放进的那几份（第一份是缺省）
	BoundSubscriptionID *string  `json:"bound_subscription_id"`
	BindTargets         []string `json:"bind_targets"`
}

type shopResponse struct {
	Items []shopItemResponse `json:"items"`
}

func (h *Handler) shop(c *gin.Context) {
	p, ok := authn.From(c.Request.Context())
	if !ok || p.UserID == uuid.Nil {
		httpx.Fail(c, errs.New(errs.Unauthorized))
		return
	}
	list, err := h.svc.ShopList(c.Request.Context(), p.UserID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := shopResponse{Items: make([]shopItemResponse, 0, len(list))}
	for _, it := range list {
		row := shopItemResponse{
			ID: it.ID.String(), Name: it.Name, Description: it.Description, Prices: make([]shopPriceResponse, len(it.Prices)),
			Held: it.Held, HeldUntil: it.HeldUntil,
			// 能不能买：没持有看新购开关；持有且有到期日看续费开关；长期有效的不用买
			CanBuy:              !it.Held && it.AllowNew,
			CanRenew:            it.Held && it.HeldUntil != nil && it.AllowRenewal,
			BoundSubscriptionID: idString(it.BoundSubscription),
			BindTargets:         idStrings(it.BindTargets),
		}
		for i, pr := range it.Prices {
			cents, err := money.ToCents(pr.Amount)
			if err != nil {
				httpx.Fail(c, errs.Wrap(errs.Internal, err))
				return
			}
			row.Prices[i] = shopPriceResponse{ID: pr.ID.String(), Interval: pr.Interval, IntervalCount: pr.IntervalCount, Amount: cents}
		}
		out.Items = append(out.Items, row)
	}
	httpx.OK(c, out)
}

// registerProducts 注册商品的后台路由：读要登录；上架、改、下架要重新认证并防重试。
func (h *Handler) registerProducts(v1 *gin.RouterGroup, k route.Kit) {
	v1.GET("/node-products", k.RequireAuth, h.listProducts)
	v1.POST("/node-products", k.RequireAuth, k.Idempotency("node_product_create"), h.createProduct)
	v1.PATCH("/node-products/:id", k.RequireAuth, k.Idempotency("node_product_update"), h.patchProduct)
	v1.POST("/node-products/:id/archive", k.RequireAuth, k.Idempotency("node_product_archive"), h.archiveProduct)
}
