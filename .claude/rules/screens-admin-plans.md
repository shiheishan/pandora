---
paths:
  - "panel/frontend/src/admin/screens/plans/**"
---

# 后台 · 套餐
> 按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 套餐列表：行内开关与菜单、价格列瘦身、状态筛选、行末编辑、手机布局 → `screens-admin-plans-list.md`（`plans/PlanList*`、`listActions*`）
> - 套餐详情与新建：一张表单一次保存、同时更新老用户、用户端预览、流量清零、加油包、权限组、说明排版 → `screens-admin-plans-detail.md`（`plans/PlanDetail*`、`PlanEditForm*`、`write*`、`CreateModal*`、`PlanPreview*`、`previewModel*`）

- 独立节点商品（2026-11-06）：具体套餐详情 `/plans/<id>/nodes` 管理所属商品，复用 `nodes/ProductsTab.tsx` 的价格与销售表单；新建带 `plan_id`，只选节点列表已打开 `allow_standalone_sale` 且本套餐未配置的节点。商品自身 `row_version` 管编辑冲突；套餐归属创建后不可改。节点模块不再有商品页签，旧 `/nodes/products` 返回套餐列表。遗留 `plan_id=null` 商品本次不迁移、不停卖。
- 不挂套餐的独立节点商品（2026-11-30）：套餐列表类型筛选末尾「独立节点」（`/plans?kind=nodes`，`PlanList` 的 `ListKind`）渲染不传 `planId` 的 `ProductsTab`：列出全部商品（多一列「卖给」：任一订阅用户 / 某套餐用户），在这里新建的不带 `plan_id`。可选节点按同一范围算占用（`sellableNodes` 第三参，与迁移 00114 的两条部分唯一索引同口径）。节点模块页签已满 4 个（11-25 上限），所以不放节点页。

- 两类套餐的口径见 `redesign-2026-10-16.md`「套餐」。一次性套餐的价格与有效天数在详情表单的「价格与有效期」里改；销售设置里一次性套餐没有「允许续费」，请求体 `allow_renewal` 恒 false。
- 详情整张表单 `PUT v1/plans/:id` 一次保存（见 `screens-admin-plans-detail.md`）；列表行内的新购 / 续费开关仍走 `PUT v1/plans/:id/sales`。都带套餐的 `expected_row_version` 与幂等键；写后先用 `api.ts` 的 `useApplyPlan` 把响应里的详情写回缓存（下一次写拿到新 row_version），再按前缀失效。详情与列表的写统一走 `write.ts`（`usePlanWrite`、`useSavePlan`）。
- 新建是一步 `POST v1/plans`：订阅只带填了的档（`prices`），一次性只带 `unit_amount` + `validity_days`，另一类型的键不出现；`publish: true` 时发布失败（没有可服务节点、没有在售价）整单不建。422 的 `prices.<i>` 指的是**发出去的第 i 档**，经 `createFieldKey` 映射回表单的 `tier.<周期>`。套餐代码由后端按名称生成，前端 `autoCode` 只做预览，规则与 Go `catalog/service/code.go` 逐条相同，改一边要改另一边（假后端 `dev/mock/admin/plans-store.ts` 也有一份）。

- 写失败走 `failure.ts` 的 `useCatalogFailure`：只有 422 的 `fields` 给表单（没有表单可标的写把 fields 的话 Toast 出来）；409 的 `fields` 是乐观锁现值，Toast 信封原文，并重拉数据。不要直接用通用 `useFailure`。
- 文案、换算、校验、请求体都在 `model.ts`（配 `model.test.ts`），组件只摆放。金额只有人民币；界面的 GB 是 GiB（与后端一致），限速按 Mbps 填、发 kbps（×1000）。
- 别的模块在用：`api.ts` 的 `usePlans`（订单页人工开单）、`planOptionsKey`（用户、内容）、`model.ts` 的 `periodLabel(interval: string, count)`（订单页）、`schemas.ts` 的 `PlanRow` / `PriceRow`（订单页）。改这些先看引用方。

- 权限组（2026-11-03，用户：「套餐默认勾选所有节点，外面没必要展示节点，展示权限组；测试数据不要留」，对照 Xboard 的权限组）：界面与后端文案里「节点池」一律叫**权限组**，套餐里的「线路」也叫权限组（库表、接口键 `pool_ids`、代码名 `pool` 不变；用户组 `user_groups` 仍叫「用户组」，别和权限组混）。（权限组默认全选的做法 2026-11-05 取消，改成必选一个，见上一条「服务器分组」）；套餐列表的权限组列绑着全部时写「全部权限组」，否则写名字（`lineLabel`）；新建弹窗与详情里权限组行不再写「N 个节点」（节点数只在节点与服务器页看），但「选的权限组里没有可下发节点」的警告照旧。
