---
paths:
  - "panel/internal/module/order/service/node_*"
  - "panel/internal/module/order/handler/node_shop*"
---

# 订单模块：独立节点购买（`KindNode`）

- `service/node_shop.go`：门户商品列表 `NodeShop`（`GET v1/me/node-shop`，只挂登录、不挂下单开关；每项带 `bind_targets`〔新买可选的那几份，到期晚的在前〕与 `bound_subscription_id`，不回节点名）、取价 `nodePurchaseOffer`（先经 catalog `NodeProductOffer` 核商品与价格档能卖，再判资格与持有）、报价 `nodeProductOffers`。资格认买家生效中的任一套餐（一次性也算，用户 2026-12-02 定，取代 11-11「一次性不算」）：挂了套餐的商品要正好是那个套餐，没挂套餐的旧商品要有任意一个（`shopEligible`）；持有长期有效的授权回 409，持有到期的是续费（看续费开关），否则看新购开关。已持有授权的买家续费不再要生效套餐、商品列表也照常显示（用户 2026-11-21 定：买了之后普通套餐过期不影响节点；`requireLiveSubscription` 对持有者放行，`nodePurchaseOffer` 只对新购判资格）。
- `node_order.go`：下单（落点由 subscription 的 `NodeBindTarget` 定，续费沿用原来那份）、履约 `fulfilNode`（catalog `NodeProduct` 取节点 → subscription `ApplyNodePurchase`）；`archived.go` 付款时经 catalog `NodeProductArchived` 判下架。
- 守卫：`node_order_pg_test.go`（`TestNodeOrderLifecyclePG`、`TestNodeShopNeedsTimedPlanPG`）、`handler/node_shop_test.go`。

> 从 `module-order.md` 拆出，按路径单独加载；历史理由与完整原文在 `docs/rules-history/module-order.md`。
