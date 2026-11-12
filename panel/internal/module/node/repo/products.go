package repo

// 独立节点商品（node_products、node_product_prices 表）的数据访问层。

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/node/model"
	"github.com/aegispanel/aegis/internal/pkg/db"
)

var (
	// ErrProductExists 表示这个节点已经有在售商品（node_products_active_node_uidx）。
	ErrProductExists = errors.New("node: 这个节点已经有在售的商品")
	// ErrPriceExists 表示同一周期已有在售价格档（node_product_prices_active_uidx）。
	ErrPriceExists = errors.New("node: 同一周期已有在售价格")
	// ErrProductCheck 表示商品或价格数据不满足库 CHECK 约束。
	ErrProductCheck = errors.New("node: 商品数据不满足库约束")
)

var productErrs = db.ConstraintErrors{
	ByCode: map[string]error{db.CodeCheck: ErrProductCheck},
	ByName: map[string]error{
		"node_products_active_plan_node_uidx":   ErrProductExists,
		"node_products_active_legacy_node_uidx": ErrProductExists,
		"node_product_prices_active_uidx":       ErrPriceExists,
	},
}

// ProductRow 是商品加节点展示名与节点是否可用（列表用）。
type ProductRow struct {
	model.NodeProduct
	NodeName string
	// NodeLive 为假表示节点已退役或不可下发：商品不该再卖
	NodeLive bool
}

const productSelect = `
	SELECT p.*, coalesce(nullif(n.display_name, ''), n.name) AS node_name,
	       (n.retired_at IS NULL AND n.deleted_at IS NULL AND (p.plan_id IS NULL OR n.allow_standalone_sale)) AS node_live
	  FROM node_products p JOIN nodes n ON n.id = p.node_id`

// ListProducts 列出全部商品（含已下架的），排序值小的在前。永不为 nil。
func (r *Repo) ListProducts(ctx context.Context) ([]ProductRow, error) {
	var out []ProductRow
	if err := r.d.Conn(ctx).Raw(productSelect + ` ORDER BY (p.status = 'active') DESC, p.sort_order, p.created_at DESC, p.id`).Scan(&out).Error; err != nil {
		return nil, err
	}
	if out == nil {
		out = []ProductRow{}
	}
	return out, nil
}

// ProductByID 取一个商品；forUpdate 加行锁。没有返回 false。
func (r *Repo) ProductByID(ctx context.Context, id uuid.UUID, forUpdate bool) (ProductRow, bool, error) {
	var out []ProductRow
	if err := r.d.Conn(ctx).Raw(productSelect+` WHERE p.id = ?`+forUpdateOf(forUpdate, "p"), id).Scan(&out).Error; err != nil || len(out) == 0 {
		return ProductRow{}, false, err
	}
	return out[0], true, nil
}

func forUpdateOf(on bool, alias string) string {
	if on {
		return " FOR UPDATE OF " + alias
	}
	return ""
}

// ProductByPrice 按价格档 id 取它所属的商品与这一档；forUpdate 锁商品行。没有返回 false。
func (r *Repo) ProductByPrice(ctx context.Context, priceID uuid.UUID, forUpdate bool) (ProductRow, model.NodeProductPrice, bool, error) {
	var price model.NodeProductPrice
	if err := r.d.Conn(ctx).Raw(`SELECT * FROM node_product_prices WHERE id = ?`, priceID).Scan(&price).Error; err != nil {
		return ProductRow{}, model.NodeProductPrice{}, false, err
	}
	if price.ID == uuid.Nil {
		return ProductRow{}, model.NodeProductPrice{}, false, nil
	}
	p, ok, err := r.ProductByID(ctx, price.ProductID, forUpdate)
	return p, price, ok, err
}

// InsertProduct 新增商品。这个节点已有在售商品返回 ErrProductExists。
func (r *Repo) InsertProduct(ctx context.Context, p *model.NodeProduct) error {
	return productErrs.Map(r.d.Conn(ctx).Create(p).Error)
}

// UpdateProduct 改商品的可编辑列并把 row_version 加一；只改 row_version = expected 的行，返回是否改到。
func (r *Repo) UpdateProduct(ctx context.Context, id uuid.UUID, expected int64, fields map[string]any) (bool, error) {
	fields["row_version"] = expected + 1
	fields["updated_at"] = time.Now()
	res := r.d.Conn(ctx).Model(&model.NodeProduct{}).Where("id = ? AND row_version = ?", id, expected).Updates(fields)
	return res.RowsAffected == 1, productErrs.Map(res.Error)
}

// PricesByProducts 取这些商品的全部价格档（含已归档）：商品 id → 价格档，按周期长短排。
func (r *Repo) PricesByProducts(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]model.NodeProductPrice, error) {
	out := map[uuid.UUID][]model.NodeProductPrice{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []model.NodeProductPrice
	err := r.d.Conn(ctx).Raw(`
		SELECT * FROM node_product_prices WHERE product_id IN ?
		 ORDER BY product_id, (status = 'active') DESC, billing_interval DESC, interval_count, created_at`, ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, p := range rows {
		out[p.ProductID] = append(out[p.ProductID], p)
	}
	return out, nil
}

// InsertPrice 新增一档价格。同一周期已有在售档返回 ErrPriceExists。
func (r *Repo) InsertPrice(ctx context.Context, p *model.NodeProductPrice) error {
	return productErrs.Map(r.d.Conn(ctx).Create(p).Error)
}

// ArchivePrice 把一档在售价格归档（订单行引用它，不能删）。
func (r *Repo) ArchivePrice(ctx context.Context, id uuid.UUID, now time.Time) error {
	return r.d.Conn(ctx).Exec(
		`UPDATE node_product_prices SET status = 'archived', archived_at = ? WHERE id = ? AND status = 'active'`, now, id).Error
}

// ActiveGrantFor 取某用户在某节点上的有效（未收回；是否到期由调用方看 expires_at）授权并加行锁。没有返回 false。
// NodeProductPlans 是这个节点挂过的商品所属的套餐（含已下架的商品，去重）；open 为真表示没有商品、或有没挂套餐的旧商品，
// 此时不限套餐。改绑时判「只能绑同一个套餐的订阅」用。
func (r *Repo) NodeProductPlans(ctx context.Context, nodeID uuid.UUID) (plans []uuid.UUID, open bool, err error) {
	var rows []struct{ PlanID *uuid.UUID }
	if err := r.d.Conn(ctx).Raw(`SELECT DISTINCT plan_id FROM node_products WHERE node_id = ?`, nodeID).Scan(&rows).Error; err != nil {
		return nil, false, err
	}
	if len(rows) == 0 {
		return nil, true, nil
	}
	for _, row := range rows {
		if row.PlanID == nil {
			open = true
			continue
		}
		plans = append(plans, *row.PlanID)
	}
	return plans, open, nil
}

func (r *Repo) ActiveGrantFor(ctx context.Context, nodeID, userID uuid.UUID) (model.NodeGrant, bool, error) {
	var out []model.NodeGrant
	err := r.d.Conn(ctx).Raw(
		`SELECT * FROM node_grants WHERE node_id = ? AND user_id = ? AND status = 'active' FOR UPDATE`, nodeID, userID).Scan(&out).Error
	if err != nil || len(out) == 0 {
		return model.NodeGrant{}, false, err
	}
	return out[0], true, nil
}

// ExpireGrantByID 把一条有效授权翻成 expired（购买时遇到已过期、周期任务还没翻的旧授权先收口）。
func (r *Repo) ExpireGrantByID(ctx context.Context, id uuid.UUID, now time.Time) (bool, error) {
	res := r.d.Conn(ctx).Exec("UPDATE node_grants SET status = 'expired', updated_at = ? WHERE id = ? AND status = 'active'", now, id)
	return res.RowsAffected == 1, res.Error
}
