---
paths:
  - "panel/frontend/src/admin/screens/plans/PlanDetail*"
  - "panel/frontend/src/admin/screens/plans/PlanEditForm*"
  - "panel/frontend/src/admin/screens/plans/write*"
  - "panel/frontend/src/admin/screens/plans/CreateModal*"
  - "panel/frontend/src/admin/screens/plans/PlanPreview*"
  - "panel/frontend/src/admin/screens/plans/previewModel*"
  - "panel/frontend/dev/mock/admin/plans*"
---
# 后台 · 套餐：详情、新建与保存

- 详情是整页（kit `DetailPage`，外框 `DETAIL_ROUTES` 已登记 `plans`）。页头有返回「套餐」（带回列表查询串）、标题、状态 / 推荐标签、副行 `planSubtitle`（类型 · N 个有效订阅）。页头下面是状态横幅（kit `StatusBanner` + `model.ts` 的 `planBanner`），依次判断：还没上架 → 没绑权限组 → 权限组里没有可下发节点 → 在售中 / 已上架未对外售卖。页签只有 概览 / 独立节点商品（`DETAIL_TABS`，地址 `/plans/<id>`、`/plans/<id>/nodes`）。右栏是「用户端预览」和「基本资料」（`basicFacts`：代码、类型、流量清零、当前版本）。列表一次取全量，搜索与筛选在前端做。
- 概览是一张表单，一次保存（2026-11-29 用户选 B，照 GVBoard，`PlanEditForm.tsx`）。它取代了原来七个分区各自的编辑弹窗、「待发布 → 发布 vN」和发布记录页签。
  - 分区依次是：基本资料；价格（订阅六档：月 1/3/6、年 1/2/3，留空 = 不卖）或价格与有效期（一次性）；用量；流量重置；销售；权限组；流量加油包（只订阅有）。
  - 底部两个勾选项：「同时更新老用户」只在已上架的订阅套餐上显示（`canSyncExisting`）；「保存后上架（开始售卖）」只在还没上架的套餐上显示。最后是「保存」，没改动时不可点（`editDirty`）。
  - `model.ts` 分工：`editForm` 出表单，`editProblems` 校验，`editBody` 拼请求体，`savedToast` 出成功提示。422 的 `prices.<i>` 经 `editFieldKey` 映射回 `tier.<周期>`。
- 写入走 `write.ts` 的 `useSavePlan`：发 `PUT v1/plans/:id`，回 `{plan, synced_subscriptions}`（`planSaveResponseSchema`）。
  - 幂等键用 `useIntentKey().keyFor`，失败交给 `useCatalogFailure`。
  - 成功后 `useApplyPlan` 把详情写回缓存，再按 `PK` 前缀失效；表单按返回的详情重新初始化。
- 用量：保存后立即对新购生效，不再有待发布。订阅老用户默认下个周期切换。勾「同时更新老用户」时，在用订阅当场换成新的流量、设备和限速，送的流量和已用流量保留。一次性老用户不受影响。
- 流量清零方式（`traffic_reset`：`cycle` 随计费周期 / `month` 每月重置）只在新建弹窗的「额度」小节里选：`Segmented`，只对订阅套餐显示，说明里写明「建好后不能再改」。一次性套餐恒发 `cycle`，详情里只读显示。「每周期流量 / 每月流量」这类文案一律经 `trafficFieldLabel`、`resetLimitLabel`、`trafficEvery`，不在组件里写死。
- 流量加油包：每档填流量（GB 整数 1–10240）和价格（元），最多 6 档（`MAX_BOOST_TIERS`），随整张表单保存，字节和分由 `editBody` 换算。422 的键是 `boosts.<i>.traffic_bytes`、`boosts.<i>.price`、`boosts`。
- 权限组：一个下拉选一个（ui `Select`，`pickPool`），保存后生效。
  - 旧数据里绑了多个组的套餐会显示提示；选一个再保存，就只绑它。
  - 「选的权限组里没有可下发节点」的警告照旧（`poolBindingWarning`，只按 `deliverable_nodes` 求和）。
- 新建是一步 `POST v1/plans`（`CreateModal`，先选类型）。
  - 订阅只带填了的档，一次性只带 `unit_amount` + `validity_days`。
  - `publish: true` 时如果发布失败（没有可服务节点、没有在售价），整单不建。
  - 「预览」小节随填写实时变化（`previewModel.ts` 的 `previewFromForm`）；详情右栏的预览用 `previewFromPlan`。
  - 文件名注意：逻辑文件叫 `previewModel.ts`，组件叫 `PlanPreview.tsx`。不能叫 `planPreview.ts`：与组件只差大小写，Windows、macOS 上会撞名。
- 套餐说明的排版（对照 Xboard）：仍是纯文本，上限 2000 字。
  - 写法：每行 `- ` 开头是一条特性，`## ` 开头是小标题，`**加粗**`，其余成段。
  - 解析在 `ui/richTextParse.ts`（纯函数，不产出 HTML 字符串），渲染在 `ui/RichText.tsx`（按文本渲染，不用 `dangerouslySetInnerHTML`），用户端 `PlanCard` 和后台预览共用。
  - 编辑框提示是 `DESCRIPTION_HINT`。逻辑文件不能叫 `richText.ts`（同样是只差大小写）。
- 假后端 `dev/mock/admin/plans.ts` 的 `PUT /v1/plans/:id` 照 Go `plan_save.go` 写：先全部校验，再只写变了的块；同步老用户只回在用订阅数，不改用户的流量行。守卫：`tests/mock-admin-plans.test.ts`。

> 从 `screens-admin-plans.md` 拆出，按路径单独加载。
