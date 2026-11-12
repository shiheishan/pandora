package service

// 独立节点商品（node_products）：一个商品 = 一个节点，用户在门户买了加进自己的订阅线路（V-84 二期）。
// 价格只许月 / 季 / 半年 / 年 / 2 年 / 3 年六档，只追加：改价 = 归档旧档、新建一档，订单行指向下单时那一档。
// 购买落到独立节点授权（grants.go）：没有有效授权就新建（来源 order），已有就在原到期日上顺延一个周期。
// 商品下架后不能再买，已购的授权不受影响；本文件的 PurchaseOffer / ApplyPurchase 是 order 模块下单与履约调用的口。

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	catalogsvc "github.com/aegispanel/aegis/internal/module/catalog/service"
	"github.com/aegispanel/aegis/internal/module/node/model"
	"github.com/aegispanel/aegis/internal/module/node/repo"
	subsvc "github.com/aegispanel/aegis/internal/module/subscription/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 商品与价格状态（库里 CHECK 同口径）。
const (
	ProductActive   = "active"
	ProductArchived = "archived"

	productNameMax = 120
	productDescMax = 1000
)

// ReasonPriceGone 是「所选价格已下架」409 的 fields.reason，与 catalog 同值：门户据此重新报价，不按文案认。
const ReasonPriceGone = "price_gone"

// ProductPrice 是商品的一档价格。
type ProductPrice struct {
	ID            uuid.UUID
	Interval      string
	IntervalCount int
	Amount        decimal.Decimal
	Status        string
}

// Product 是一个独立节点商品（后台与门户列表共用）。
type Product struct {
	ID           uuid.UUID
	PlanID       *uuid.UUID
	NodeID       uuid.UUID
	NodeName     string
	NodeLive     bool
	Name         string
	Description  string
	Status       string
	AllowNew     bool
	AllowRenewal bool
	SortOrder    int
	RowVersion   int64
	CreatedAt    time.Time
	// Prices 是全部价格档：在售的在前
	Prices []ProductPrice
}

// PriceInput 是一档要在售的价格。
type PriceInput struct {
	Interval      string
	IntervalCount int
	Amount        decimal.Decimal
}

// ProductInput 是新建商品的入参。
type ProductInput struct {
	PlanID       uuid.UUID
	NodeID       uuid.UUID
	Name         string
	Description  string
	AllowNew     bool
	AllowRenewal bool
	SortOrder    int
	Prices       []PriceInput
}

// ProductPatch 是改商品的入参：只改传了的项；Prices 非 nil 时整体替换在售价格（没变的档不动，变了的归档旧档再新建）。
type ProductPatch struct {
	RowVersion   int64
	Name         *string
	Description  *string
	AllowNew     *bool
	AllowRenewal *bool
	SortOrder    *int
	Prices       *[]PriceInput
}

func priceKey(interval string, count int) string { return interval + ":" + strconv.Itoa(count) }

var priceTiers = map[string]bool{"month:1": true, "month:3": true, "month:6": true, "year:1": true, "year:2": true, "year:3": true}

func checkPriceInputs(in []PriceInput) error {
	if len(in) == 0 {
		return inventoryInvalid("prices", "至少要开一档价格")
	}
	seen := map[string]bool{}
	for _, p := range in {
		k := priceKey(p.Interval, p.IntervalCount)
		if !priceTiers[k] {
			return inventoryInvalid("prices", "周期只能是月付、季付、半年付、年付")
		}
		if seen[k] {
			return inventoryInvalid("prices", "同一个周期不能重复")
		}
		seen[k] = true
		if !p.Amount.IsPositive() || p.Amount.Exponent() < -2 || p.Amount.GreaterThan(decimal.NewFromInt(1_000_000)) {
			return inventoryInvalid("prices", "价格要大于 0，最多两位小数")
		}
	}
	return nil
}

func checkProductText(name, desc string) (string, string, error) {
	name, desc = strings.TrimSpace(name), strings.TrimSpace(desc)
	if n := utf8.RuneCountInString(name); n < 1 || n > productNameMax {
		return "", "", inventoryInvalid("name", "名称是 1 到 120 个字")
	}
	if utf8.RuneCountInString(desc) > productDescMax {
		return "", "", inventoryInvalid("description", "说明最多 1000 个字")
	}
	return name, desc, nil
}

func productView(r repo.ProductRow, prices []model.NodeProductPrice) Product {
	p := r.NodeProduct
	out := Product{
		ID: p.ID, PlanID: p.PlanID, NodeID: p.NodeID, NodeName: r.NodeName, NodeLive: r.NodeLive, Name: p.Name, Description: p.Description,
		Status: p.Status, AllowNew: p.AllowNewPurchase, AllowRenewal: p.AllowRenewal, SortOrder: p.SortOrder,
		RowVersion: p.RowVersion, CreatedAt: p.CreatedAt, Prices: make([]ProductPrice, len(prices)),
	}
	for i, pr := range prices {
		out.Prices[i] = ProductPrice{ID: pr.ID, Interval: pr.BillingInterval, IntervalCount: pr.IntervalCount, Amount: pr.UnitAmount, Status: pr.Status}
	}
	return out
}

// ListProducts 列出全部商品（含已下架的）与各自的价格档。
func (s *Service) ListProducts(ctx context.Context) ([]Product, error) {
	rows, err := s.repo.ListProducts(ctx)
	if err != nil {
		return nil, err
	}
	return s.productViews(ctx, rows)
}

func (s *Service) productViews(ctx context.Context, rows []repo.ProductRow) ([]Product, error) {
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	prices, err := s.repo.PricesByProducts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Product, len(rows))
	for i, r := range rows {
		out[i] = productView(r, prices[r.ID])
	}
	return out, nil
}

func shopMapDBErr(err error) error {
	switch {
	case errors.Is(err, repo.ErrProductExists):
		return errs.Newf(errs.Conflict, "这个节点已经有在售的商品，先下架它再新建")
	case errors.Is(err, repo.ErrPriceExists):
		return errs.Newf(errs.Conflict, "同一个周期已有在售价格")
	case errors.Is(err, repo.ErrProductCheck):
		return errs.Newf(errs.ValidationFailed, "商品数据不合法")
	}
	return err
}

// CreateProduct 把一个节点上架成商品。节点不存在或已退役回校验错误；这个节点已有在售商品回 Conflict。
func (s *Service) CreateProduct(ctx context.Context, in ProductInput) (Product, error) {
	if in.PlanID == uuid.Nil {
		return Product{}, inventoryInvalid("plan_id", "请选择所属套餐")
	}
	if s.catalog == nil {
		return Product{}, errs.New(errs.Unavailable)
	}
	plans, err := s.catalog.PlansByIDs(ctx, []uuid.UUID{in.PlanID})
	if err != nil {
		return Product{}, err
	}
	plan, ok := plans[in.PlanID]
	if !ok {
		return Product{}, inventoryInvalid("plan_id", "套餐不存在")
	}
	if plan.Kind != catalogsvc.KindSubscription {
		return Product{}, inventoryInvalid("plan_id", "独立节点只能挂在订阅套餐下，一次性套餐不能买")
	}
	name, desc, err := checkProductText(in.Name, in.Description)
	if err != nil {
		return Product{}, err
	}
	if err := checkPriceInputs(in.Prices); err != nil {
		return Product{}, err
	}
	var out Product
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		node, ok, err := s.repo.NodeByID(ctx, in.NodeID, true)
		if err != nil {
			return err
		}
		if !ok || node.RetiredAt != nil {
			return inventoryInvalid("node_id", "节点不存在或已退役")
		}
		if !node.AllowStandaloneSale {
			return inventoryInvalid("node_id", "请先在节点列表打开独立售卖")
		}
		p := &model.NodeProduct{
			PlanID: &in.PlanID,
			NodeID: in.NodeID, Name: name, Description: desc, Status: ProductActive,
			AllowNewPurchase: in.AllowNew, AllowRenewal: in.AllowRenewal, SortOrder: in.SortOrder,
		}
		if err := s.repo.InsertProduct(ctx, p); err != nil {
			return shopMapDBErr(err)
		}
		for _, pr := range in.Prices {
			row := &model.NodeProductPrice{ProductID: p.ID, BillingInterval: pr.Interval, IntervalCount: pr.IntervalCount, UnitAmount: pr.Amount, Status: ProductActive}
			if err := s.repo.InsertPrice(ctx, row); err != nil {
				return shopMapDBErr(err)
			}
		}
		if err := s.audit.Write(ctx, auditsvc.Event{
			Action: "node.product_create", ResourceType: "node_product", ResourceID: &p.ID,
			Data: map[string]any{"plan_id": in.PlanID.String(), "node_id": in.NodeID.String(), "name": name, "prices": priceAudit(in.Prices)},
		}); err != nil {
			return err
		}
		out, err = s.productByID(ctx, p.ID)
		return err
	})
	return out, err
}

func priceAudit(in []PriceInput) []string {
	out := make([]string, len(in))
	for i, p := range in {
		out[i] = priceKey(p.Interval, p.IntervalCount) + "=" + p.Amount.StringFixed(2)
	}
	return out
}

func (s *Service) productByID(ctx context.Context, id uuid.UUID) (Product, error) {
	r, ok, err := s.repo.ProductByID(ctx, id, false)
	if err != nil {
		return Product{}, err
	}
	if !ok {
		return Product{}, errs.New(errs.NotFound)
	}
	prices, err := s.repo.PricesByProducts(ctx, []uuid.UUID{id})
	if err != nil {
		return Product{}, err
	}
	return productView(r, prices[id]), nil
}

// UpdateProduct 改商品：名称、说明、新购与续费开关、排序、价格。row_version 不符回 Conflict。已下架的商品不能改。
func (s *Service) UpdateProduct(ctx context.Context, id uuid.UUID, in ProductPatch) (Product, error) {
	fields := map[string]any{}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if n := utf8.RuneCountInString(name); n < 1 || n > productNameMax {
			return Product{}, inventoryInvalid("name", "名称是 1 到 120 个字")
		}
		fields["name"] = name
	}
	if in.Description != nil {
		desc := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(desc) > productDescMax {
			return Product{}, inventoryInvalid("description", "说明最多 1000 个字")
		}
		fields["description"] = desc
	}
	if in.AllowNew != nil {
		fields["allow_new_purchase"] = *in.AllowNew
	}
	if in.AllowRenewal != nil {
		fields["allow_renewal"] = *in.AllowRenewal
	}
	if in.SortOrder != nil {
		fields["sort_order"] = *in.SortOrder
	}
	if in.Prices != nil {
		if err := checkPriceInputs(*in.Prices); err != nil {
			return Product{}, err
		}
	}
	if len(fields) == 0 && in.Prices == nil {
		return Product{}, inventoryInvalid("name", "没有要改的内容")
	}
	var out Product
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		cur, ok, err := s.repo.ProductByID(ctx, id, true)
		if err != nil {
			return err
		}
		if !ok {
			return errs.New(errs.NotFound)
		}
		if cur.Status != ProductActive {
			return errs.Newf(errs.Conflict, "这个商品已下架，不能再改")
		}
		if cur.RowVersion != in.RowVersion {
			return errs.Newf(errs.Conflict, "商品刚被别人改过，请刷新后再改")
		}
		changed := make([]string, 0, len(fields)+1)
		for k := range fields {
			changed = append(changed, k)
		}
		if in.Prices != nil {
			if err := s.replacePrices(ctx, id, *in.Prices); err != nil {
				return err
			}
			changed = append(changed, "prices")
		}
		if ok, err := s.repo.UpdateProduct(ctx, id, in.RowVersion, fields); err != nil {
			return shopMapDBErr(err)
		} else if !ok {
			return errs.Newf(errs.Conflict, "商品刚被别人改过，请刷新后再改")
		}
		data := map[string]any{"changed": changed}
		if in.Prices != nil {
			data["prices"] = priceAudit(*in.Prices)
		}
		if err := s.audit.Write(ctx, auditsvc.Event{Action: "node.product_update", ResourceType: "node_product", ResourceID: &id, Data: data}); err != nil {
			return err
		}
		out, err = s.productByID(ctx, id)
		return err
	})
	return out, err
}

// replacePrices 把商品的在售价格换成 want：没变的档不动，不在 want 里的或金额变了的归档，新增与变了的新建。
func (s *Service) replacePrices(ctx context.Context, productID uuid.UUID, want []PriceInput) error {
	prices, err := s.repo.PricesByProducts(ctx, []uuid.UUID{productID})
	if err != nil {
		return err
	}
	wantBy := map[string]PriceInput{}
	for _, w := range want {
		wantBy[priceKey(w.Interval, w.IntervalCount)] = w
	}
	have := map[string]bool{}
	now := s.now()
	for _, p := range prices[productID] {
		if p.Status != ProductActive {
			continue
		}
		k := priceKey(p.BillingInterval, p.IntervalCount)
		if w, ok := wantBy[k]; ok && w.Amount.Equal(p.UnitAmount) {
			have[k] = true
			continue
		}
		if err := s.repo.ArchivePrice(ctx, p.ID, now); err != nil {
			return err
		}
	}
	for k, w := range wantBy {
		if have[k] {
			continue
		}
		row := &model.NodeProductPrice{ProductID: productID, BillingInterval: w.Interval, IntervalCount: w.IntervalCount, UnitAmount: w.Amount, Status: ProductActive}
		if err := s.repo.InsertPrice(ctx, row); err != nil {
			return shopMapDBErr(err)
		}
	}
	return nil
}

// ArchiveProduct 下架商品：不能再新购或续费，已购的授权照常到期。row_version 不符回 Conflict；已下架回 Conflict。
func (s *Service) ArchiveProduct(ctx context.Context, id uuid.UUID, rowVersion int64) (Product, error) {
	var out Product
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		cur, ok, err := s.repo.ProductByID(ctx, id, true)
		if err != nil {
			return err
		}
		if !ok {
			return errs.New(errs.NotFound)
		}
		if cur.Status != ProductActive {
			return errs.Newf(errs.Conflict, "这个商品已经下架")
		}
		if cur.RowVersion != rowVersion {
			return errs.Newf(errs.Conflict, "商品刚被别人改过，请刷新后再改")
		}
		if ok, err := s.repo.UpdateProduct(ctx, id, rowVersion, map[string]any{"status": ProductArchived}); err != nil {
			return err
		} else if !ok {
			return errs.Newf(errs.Conflict, "商品刚被别人改过，请刷新后再改")
		}
		if err := s.audit.Write(ctx, auditsvc.Event{Action: "node.product_archive", ResourceType: "node_product", ResourceID: &id, Data: map[string]any{"name": cur.Name}}); err != nil {
			return err
		}
		out, err = s.productByID(ctx, id)
		return err
	})
	return out, err
}

// ---------------------------------------------------------------------------
// 门户：商品列表与买家当前持有
// ---------------------------------------------------------------------------

// ShopItem 是门户商品列表的一项：在售商品加这个买家当前的持有情况。
type ShopItem struct {
	Product
	// Held 为真表示买家此刻持有这个节点的有效授权；HeldUntil 为空表示长期有效（后台赠的），不能再买
	Held      bool
	HeldUntil *time.Time
	// Source 是持有授权的来源（admin / order），没持有为空
	Source string
	// BoundSubscription 是持有时节点放在哪一份（为空 = 还没放进任何一份）
	BoundSubscription *uuid.UUID
	// BindTargets 是新买时能放进的那几份（到期晚的在前，第一份是缺省）
	BindTargets []uuid.UUID
}

// ShopList 列出门户可见的在售商品：商品在售、节点没退役、至少有一档在售价格；带买家的持有情况。
func (s *Service) ShopList(ctx context.Context, userID uuid.UUID) ([]ShopItem, error) {
	rows, err := s.repo.ListProducts(ctx)
	if err != nil {
		return nil, err
	}
	liveSubs, err := s.shopLiveSubs(ctx, userID)
	if err != nil {
		return nil, err
	}
	allowed := planSet(liveSubs)
	live := rows[:0:0]
	for _, r := range rows {
		if r.Status == ProductActive && r.NodeLive && shopEligible(allowed, r.PlanID) {
			live = append(live, r)
		}
	}
	views, err := s.productViews(ctx, live)
	if err != nil {
		return nil, err
	}
	grants, err := s.repo.ListGrantsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	held := map[uuid.UUID]model.NodeGrant{}
	for _, g := range grants {
		if g.Status == GrantActive && (g.ExpiresAt == nil || g.ExpiresAt.After(now)) {
			held[g.NodeID] = g.NodeGrant
		}
	}
	out := make([]ShopItem, 0, len(views))
	for _, v := range views {
		active := v.Prices[:0:0]
		for _, p := range v.Prices {
			if p.Status == ProductActive {
				active = append(active, p)
			}
		}
		if len(active) == 0 {
			continue
		}
		v.Prices = active
		it := ShopItem{Product: v, BindTargets: shopTargets(liveSubs, v.PlanID)}
		if g, ok := held[v.NodeID]; ok {
			it.Held, it.HeldUntil, it.Source, it.BoundSubscription = true, g.ExpiresAt, g.Source, g.SubscriptionID
		}
		out = append(out, it)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// order 模块的口：下单取价、履约落授权
// ---------------------------------------------------------------------------

// PurchaseOffer 是按价格档解出来的一次购买：下单时校验过的商品、价格与买家当前的持有情况。
type PurchaseOffer struct {
	ProductID     uuid.UUID
	ProductName   string
	NodeID        uuid.UUID
	NodeName      string
	PriceID       uuid.UUID
	Interval      string
	IntervalCount int
	Amount        decimal.Decimal
	// Renewal 为真表示买家已有这个节点的有效授权，这次是续费（在原到期日上顺延）
	Renewal bool
	// CurrentEnd 是续费时原授权的到期日
	CurrentEnd *time.Time
	// PlanID 是商品挂的套餐（旧商品为 nil）：新买时绑的那份订阅必须是这个套餐的
	PlanID *uuid.UUID
	// BoundSubscription 是续费时原授权绑的那份订阅（可能为空：还没绑）
	BoundSubscription *uuid.UUID
}

func priceGone(msg string) *errs.Error {
	e := errs.Newf(errs.Conflict, msg)
	e.Fields = map[string]string{"reason": ReasonPriceGone}
	return e
}

// PurchaseOffer 校验并解出一次购买：价格档在售、商品在售且对应的开关（新购 / 续费）打开、节点没退役；
// 买家手里是长期有效的授权（后台赠的）时回 Conflict：已经永久拥有，不用再买。lock 为真时锁商品行（建单事务里用）。
func (s *Service) PurchaseOffer(ctx context.Context, userID, priceID uuid.UUID, lock bool) (PurchaseOffer, error) {
	p, price, ok, err := s.repo.ProductByPrice(ctx, priceID, lock)
	if err != nil {
		return PurchaseOffer{}, err
	}
	if !ok {
		return PurchaseOffer{}, errs.New(errs.NotFound)
	}
	if p.Status != ProductActive || price.Status != ProductActive || !p.NodeLive {
		return PurchaseOffer{}, priceGone("这个节点已下架或价格已调整，请重新选择")
	}
	allowed, err := s.shopPlanIDs(ctx, userID)
	if err != nil {
		return PurchaseOffer{}, err
	}
	if len(allowed) == 0 {
		return PurchaseOffer{}, errShopNeedsTimedPlan
	}
	if !shopEligible(allowed, p.PlanID) {
		return PurchaseOffer{}, errs.Newf(errs.Conflict, "需要先有这个商品所属的生效套餐")
	}
	now := s.now()
	g, held, err := s.repo.ActiveGrantFor(ctx, p.NodeID, userID)
	if err != nil {
		return PurchaseOffer{}, err
	}
	if held && g.ExpiresAt != nil && !g.ExpiresAt.After(now) {
		held = false // 到期了、周期任务还没翻状态：当没有，购买时会顺延成从现在起算
	}
	out := PurchaseOffer{
		ProductID: p.ID, ProductName: p.Name, NodeID: p.NodeID, NodeName: p.NodeName, PriceID: price.ID,
		Interval: price.BillingInterval, IntervalCount: price.IntervalCount, Amount: price.UnitAmount, PlanID: p.PlanID,
	}
	if held {
		if g.ExpiresAt == nil {
			return PurchaseOffer{}, errs.Newf(errs.Conflict, "这个节点你已经长期拥有，不用再买")
		}
		if !p.AllowRenewal {
			return PurchaseOffer{}, errs.Newf(errs.Conflict, "这个节点暂时不能续费")
		}
		out.Renewal, out.CurrentEnd, out.BoundSubscription = true, g.ExpiresAt, g.SubscriptionID
		return out, nil
	}
	if !p.AllowNewPurchase {
		return PurchaseOffer{}, errs.Newf(errs.Conflict, "这个节点暂时不卖了")
	}
	return out, nil
}

// PurchaseApply 是履约入参：付款成功的订单把节点授权给买家。
type PurchaseApply struct {
	UserID        uuid.UUID
	ProductID     uuid.UUID
	OrderID       uuid.UUID
	OrderNo       string
	Interval      string
	IntervalCount int
	PaidAt        time.Time
	// SubscriptionID 是下单时选的那份订阅：新建授权绑它；续费时原授权还没绑才绑它，已绑的不动
	SubscriptionID *uuid.UUID
}

// ApplyPurchase 履约：买家在这个节点上没有有效授权就新建一条（来源 order，到期 = 付款时间 + 一个周期）；
// 已有且未过期就在原到期日上顺延一个周期；已过期但周期任务还没翻状态的当没有。
// 长期有效的授权不动（下单时就拒了，这里只是兜底）。
func (s *Service) ApplyPurchase(ctx context.Context, in PurchaseApply) error {
	price := subsvc.PriceSnapshot{Interval: in.Interval, IntervalCount: in.IntervalCount}
	prod, ok, err := s.repo.ProductByID(ctx, in.ProductID, false)
	if err != nil {
		return err
	}
	if !ok {
		return errs.New(errs.NotFound)
	}
	nodeID := prod.NodeID
	cur, held, err := s.repo.ActiveGrantFor(ctx, nodeID, in.UserID)
	if err != nil {
		return err
	}
	now := s.now()
	var g model.NodeGrant
	switch {
	case held && cur.ExpiresAt == nil:
		return nil
	case held && cur.ExpiresAt.After(now):
		end := subsvc.PeriodEndFor(*cur.ExpiresAt, price)
		fields := map[string]any{"expires_at": end, "order_id": in.OrderID}
		if cur.SubscriptionID == nil && in.SubscriptionID != nil {
			fields["subscription_id"] = *in.SubscriptionID
			cur.SubscriptionID = in.SubscriptionID
		}
		if err := s.repo.UpdateGrantFields(ctx, cur.ID, fields); err != nil {
			return grantMapDBErr(err)
		}
		g = cur
		g.ExpiresAt = &end
		if err := s.audit.Write(ctx, auditsvc.Event{
			Action: "node.grant_renew", ResourceType: "user", ResourceID: &in.UserID, Data: purchaseAuditData(g, nodeID, in.OrderNo),
		}); err != nil {
			return err
		}
	default:
		if held {
			// 过期未翻状态的旧授权先收口，再开新的（唯一索引只允许一条有效）
			if _, err := s.repo.ExpireGrantByID(ctx, cur.ID, now); err != nil {
				return err
			}
		}
		end := subsvc.PeriodEndFor(in.PaidAt, price)
		orderID := in.OrderID
		subID := in.SubscriptionID
		if subID == nil && held {
			subID = cur.SubscriptionID // 过期未翻状态的旧授权绑的那份，接着用
		}
		g = model.NodeGrant{
			NodeID: nodeID, UserID: in.UserID, SubscriptionID: subID, Source: GrantSourceOrder, Status: GrantActive,
			ExpiresAt: &end, Note: "节点购买 " + in.OrderNo, OrderID: &orderID,
		}
		if err := s.repo.InsertGrant(ctx, &g); err != nil {
			return grantMapDBErr(err)
		}
		if err := s.audit.Write(ctx, auditsvc.Event{
			Action: "node.grant_purchase", ResourceType: "user", ResourceID: &in.UserID, Data: purchaseAuditData(g, nodeID, in.OrderNo),
		}); err != nil {
			return err
		}
	}
	s.MarkUsersChanged(ctx)
	return nil
}

func purchaseAuditData(g model.NodeGrant, nodeID uuid.UUID, orderNo string) map[string]any {
	return map[string]any{"grant_id": g.ID.String(), "node_id": nodeID.String(), "order_no": orderNo, "expires_at": g.ExpiresAt.UTC().Format(time.RFC3339)}
}

// ProductOffers 解出一个商品的全部在售价格档对应的购买（报价用）：每档一条，Renewal / CurrentEnd 是买家当前的持有情况。
// 商品不存在回 NotFound；已下架、节点已退役或对应开关（新购 / 续费）关着，回与 PurchaseOffer 同样的 Conflict。
func (s *Service) ProductOffers(ctx context.Context, userID, productID uuid.UUID) ([]PurchaseOffer, error) {
	p, err := s.productByID(ctx, productID)
	if err != nil {
		return nil, err
	}
	out := make([]PurchaseOffer, 0, len(p.Prices))
	for _, pr := range p.Prices {
		if pr.Status != ProductActive {
			continue
		}
		o, err := s.PurchaseOffer(ctx, userID, pr.ID, false)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

// ProductArchived 报告商品此刻是否已下架（付款时判断：下架前下的待付单到账后不开通，钱转余额）。商品不存在当作已下架。
func (s *Service) ProductArchived(ctx context.Context, productID uuid.UUID) (bool, error) {
	r, ok, err := s.repo.ProductByID(ctx, productID, false)
	if err != nil {
		return false, err
	}
	return !ok || r.Status != ProductActive || !r.NodeLive, nil
}
