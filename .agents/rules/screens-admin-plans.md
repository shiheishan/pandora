---
globs:
  - "panel/frontend/src/admin/screens/plans/**"
---

# 后台 · 套餐

- 地址：`/plans`、`/plans/new`（复制时带 `copy=<id>`，刷新不丢）、`/plans/<id>`、`/plans/<id>/nodes`，查询串 `kind`、`status`、`q`；外框 `DETAIL_ROUTES` 登记了 `plans`，`rest` 非空都是整页。旧的 `/prices`、`/pools`、`/versions` 落回编辑表单。
- 列表（`PlanList.tsx`）：一次取全量，搜索与筛选在前端做，类型页签的计数只按状态筛。名称格右端只画一个例外标签（`primaryFlag`），各行对齐；手机只留名称（带主价）与「⋯」。排序：行首手柄拖动（`droppedOrder`），键盘用「⋯」里的上移、下移（`movedOrder`），两者都整份写回 `PUT v1/plans/order`，保存期间先画新顺序，提示条给「撤销」；隐藏的套餐整体排在末尾，不能拖过交界。
- 新建与编辑是同一种整页：左边表单、右边用户端卡片。分节、周期价、一次性价、付费重置共用 `PlanFields.tsx`，改一处两处都变。
  - 周期价先露月、季、年和已有价的档，其余点「添加周期」（`hiddenTiers`）；加出来或改过的档清空后不消失。点按钮加出来的排在最后，已露出的几格不换位置；每格下面留一行给「折合每月」，填到一半不把下面推下去。
  - 新建（`PlanCreate.tsx`）的预览边填边变，流量留空就写「不限流量」；连接数与付费重置收在「更多设置」，编辑页的付费重置与加油包各收成一行，收起时都写现状（`extrasBrief`、`resetBrief`、`boostBrief`）。收起的字段出错时展开并留着，不要写成跟着 `errors` 展开：改字段会清错，会当场收起。
  - 新建的权限组选项写节点数：选到空组时上架会被后端拒绝。
  - 编辑页右栏是已保存的现状（「用户现在看到的」），「同时更新老用户」的规则收在问号里，勾上才写会影响多少份。
- 类型筛选最后一项「独立节点」（`/plans?kind=nodes`，`PlanList.tsx` 的 `ListKind` / `isListKind`）不是套餐的一类：选它时整页换成 `nodes/ProductsTab`（不给 `planId`），列出全部独立节点商品，多一列「卖给」（不挂套餐写「有套餐的用户」，挂了写套餐名，套餐名取 `usePlans` 的缓存）；在这里上架的不带 `plan_id`，后端按不挂套餐处理（持有任一生效套餐的用户都能买，一次性也算，用户 12-02 定，catalog `CreateNodeProduct`）。商品表单有「每月流量（GB）」（`products.ts` 的 `trafficGb`，新建缺省 100，0 = 不限、1–102400，请求体 `traffic_bytes` 按 GiB 换算，与后端 `nodeTrafficValue` 同范围），列表的商品格写「每月 100 GB」或「流量不限」（`trafficText`）；改了只影响之后的新购与续费，已买的本期不变。套餐详情的「独立节点商品」页签仍只管挂在本套餐下的。能选哪些节点按范围算占用（`products.ts` 的 `sellableNodes`：同一套餐，或都不挂套餐，已有在售商品的节点不给选），与库里两条部分唯一索引同口径（迁移 00114）。
- 两类套餐的口径见 `redesign-2026-10-16-plans.md`「套餐」。一次性套餐没有周期价，只有价格与有效天数，没有「允许续费」，请求体 `allow_renewal` 恒 false。
- 详情整张表单一次保存 `PUT v1/plans/:id`（`write.ts` 的 `useSavePlan`，回 `{plan, synced_subscriptions}`）；列表行内的销售开关 `PUT v1/plans/:id/sales`、排序 `PUT v1/plans/order`、删除 `DELETE v1/plans/:id`（回 `mode`：没用过 `purge` 物理删除、用过 `soft` 转为已删除；确认框写明不能恢复、已买的用户用到到期但不能续费、只想暂时不卖用「销售」开关）。写都带幂等键，保存与销售开关带套餐的 `expected_row_version`；写后先用 `queries.ts` 的 `useApplyPlan` 把响应写回详情缓存（下一次写拿到新 row_version），再按前缀失效。带 `{plan}` 回执的写统一走 `write.ts` 的 `usePlanRequest`（`usePlanWrite` / `useSavePlan`）。
- 新建是一步 `POST v1/plans`：订阅只带填了的档（`prices`），一次性只带 `unit_amount` + `validity_days`，另一类型的键不出现；`publish: true` 时发布失败（没有可服务节点、没有在售价）整单不建。422 的 `prices.<i>` 指的是**发出去的第 i 档**，经 `createFieldKey` 映射回表单的 `tier.<周期>`。套餐代码由后端按名称生成（`catalog/service/code.go`），新建页不显示；假后端 `dev/mock/admin/plans-rules.ts` 照同一规则生成。
- 编辑时订阅六档全发，留空 = `unit_amount: null` 不卖这一档；至少留一档。权限组选定即替换（只绑一个），「0 节点」提示（`poolBindingWarning`）按 `deliverable_nodes` 算，与订阅下发同一口径。
- 写失败走 `failure.ts` 的 `useCatalogFailure`：只有 422 的 `fields` 给表单（没有表单可标的写把 fields 的话 Toast 出来）；409 的 `fields` 是乐观锁现值，Toast 信封原文，并重拉数据。不要直接用通用 `useFailure`。
- 文案与换算在 `logic.ts`，校验与请求体在 `form.ts`，组件只摆放。金额只有人民币；界面的 GB 是 GiB（与后端一致），限速按 Mbps 填、发 kbps（×1000）。
- 用量里的「同时连接数上限」发 `max_conns`：留空 = 不限、发 `null`；填了必须是正整数，填 0 前端就拦（「填正整数，或留空为不限」），后端同样 422。编辑时从草稿（没有草稿取当前版本）带出原值，新建页与复制套餐都带上；只在后台显示，用户端不显示。
- 别的模块在用：`queries.ts` 的 `usePlans`（订单页人工开单）、`planOptionsKey`（用户、内容）、`logic.ts` 的 `periodLabel(interval: string, count)`（订单页）、`schemas.ts` 的 `PlanRow` / `PriceRow`（订单页）。改这些先看引用方。
