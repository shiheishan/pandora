---
paths:
  - "panel/frontend/src/admin/screens/plans/PlanList*"
  - "panel/frontend/src/admin/screens/plans/listActions*"
---

# 后台 · 套餐：列表

- 列表的行内操作（2026-11-03，用户：「套餐页操作感觉很苦恼，对照 Xboard 优化」第一步，`listActions.ts` 纯函数 + `PlanList.tsx`）：价格列是每个在售周期一枚小标签（`priceChips`：月付 / 季付 / 半年付 / 年付 ¥x，最后一枚「重置包 ¥x」，没定价写「未定价」）；线路列写权限组名字（`lineLabel`，最多两个、多了「等 N 个」，池名取 `usePoolOptions`，查不到退回个数）；「新购」「续费」是行内开关（`switchView`：还没发布、一次性套餐的续费灰着并写原因），点开关先取最新详情、翻转那一项、整体写回 `PUT .../sales`（`flippedSalesBody`，销售接口是整体替换，可见范围、变更、推荐原样带回，带详情的 row_version，别人刚改过回 409 由 `useCatalogFailure` 提示）；有未发布的草稿时名称旁标黄色「有改动待发布 vN」（`pendingNote`）；行末「⋯」菜单（`rowMenu`）：查看与编辑 / 改价格（一次性套餐跳概览）/ 改线路 / 复制成新套餐。复制（`copyForm`）取详情后用在售价格、额度、线路、重置包预填新建表单（限速新建表单没有，不带），名字加「副本」，`CreateModal` 的 `initial` 接它。`Table` 为此开了 `overflowVisible`（菜单不被横向滚动容器裁掉）；开关与菜单所在格自己拦住点击与按键，不会进详情。后端为此给列表行（`planRow`）加了 `allow_new_purchase`、`allow_renewal`（`catalog/handler/dto_admin.go`，详情继承，`TestPlanRowCarriesSalesSwitches` 钉住）。

- 套餐列表状态筛选是 全部 / 已发布 / 草稿（没有归档，`filterPlans` / `kindCounts`）。删除套餐（2026-11-28 用户要求，取代原「产品里不加删除」）：行菜单最后一项「删除套餐…」，确认框（`ConfirmModal` danger）说明不能恢复、只有从没用过的能删；能不能删由后端判，用过的回 409 原文 Toast。假后端简化成只有草稿或隐藏的能删。
- 列表瘦身（2026-11-09 后台 UI 第 1 批，取代上面「价格列每档一枚小标签」与「状态筛选 全部 / 已发布 / 草稿」）：价格列两行（`listActions.ts` 的 `priceSummary`）——第一行最短周期的价（一次性就是那一个价）+ 灰字「· 共 N 档」，第二行重置包，悬停是全部价格；表 `fixedLayout`，额度 / 权限组 150、有效订阅 84、状态 80，权限组一行省略带悬停。状态筛选缺省「在用」（`model.ts` 的 `isInUse`：草稿、开着新购、或还有有效订阅），选项 在用 / 全部 / 已发布 / 草稿，「在用」不写进地址（`?status=all` 才看全部）；列表下方「另有 N 个停售且没人用的套餐，点这里看全部」（`hiddenRetiredCount`）。类型页签计数跟随状态筛选。
- 行末「编辑」文字按钮 + 「⋯」（2026-11-10 后台重做第五批，照用户列表的 `.rowActs` / `.rowLink`，列宽 96）：「编辑」直接进详情（同 `rowMenu` 的 `edit`），菜单渲染时滤掉 `edit`，剩 复制成新套餐 / 删除套餐…；`rowMenu()` 本身三项 查看与编辑 / 复制 / 删除（2026-11-29 第 2 批：价格、权限组都在详情的一张表单里，原「改价格」「改权限组」两项删了；`listActions.test.ts` 守着）。手机文字按钮隐藏，点整行进详情。
- 手机（≤639，2026-11-09 真站核对后补）：价格列也 `hideOnMobile`，主价（`priceSummary(r).main`）用全局 `m-only` 补在名称格最下一行；手机上只留名称、状态、菜单三列。固定布局下 200 宽的价格列加状态、菜单会超过 375 屏宽，把名称挤成 0 宽（真站一行 600 多像素高）。

> 从 `screens-admin-plans.md` 拆出，按路径单独加载，文字未改。
