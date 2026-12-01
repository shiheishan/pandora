---
paths:
  - "panel/frontend/src/admin/screens/billing/OrdersTab*"
  - "panel/frontend/src/admin/screens/billing/OrderPage*"
  - "panel/frontend/src/admin/screens/billing/OrderActions*"
  - "panel/frontend/src/admin/screens/billing/PurchaseLimitsDialog*"
  - "panel/frontend/src/admin/screens/billing/Orders.module.css"
---

# 后台 · 订单与收款：订单列表与详情

- 订单详情右栏的「取消原因」：系统写的代码经 `cancelReasonLabel` 翻成中文（`account_deleted` =「账号已注销」，注销账号时一并取消的待付单；`user_cancelled` =「用户自己取消」；`admin_cancelled` =「管理员取消」，后台没填原因时；超时不写取消原因）；管理员取消时填的原因原样显示。后端加了新的系统原因代码，这里同步加。
- 订单列表与详情（样稿 admin-v4）：列表「人工开单」经 kit `PageActions` 进外框页头，表格装盒（`Table boxed`），表尾左「共 N 条 · 点一行查看详情」、右 `<Pager inline>`；手机（≤639）只留订单号（下面带「用户 · 内容」）与金额（下面带状态标签）两列，其余列 `hideOnMobile`（样稿 .h-m / .m-only）。待处理到账手机收起账龄与状态，支付渠道收起今日成交与成功率（挪到渠道格里一行），收入调整收起生效日（挪到登记人后面）。详情是整页（`OrderPage.tsx`，kit `DetailPage`；地址仍是 `/billing/orders/<id>`，外框 `DETAIL_ROUTES` 登记了 `billing:orders`；返回「订单」带回列表原来的查询串 `s`/`q`/`o`/`user_id`）：页头等宽订单号 + 状态标签 + 副行 `orderMeta`（来源 · 多久前），右侧「取消订单」（`OrderActions.tsx` 的 `CancelDialog`，原因 11-10 起选填，标签「原因（选填，用户能看到）」，`model.ts` 的 `cancelReasonProblem` 只拦 >500 字：填了原样显示在用户订单详情第一行（用户 10-21 定不拆字段），没填后端记 `admin_cancelled`，用户端写「已由管理员取消」）与「标记已支付」（`MarkPaidDialogs`：先弹填写框填凭证号与收款说明，「下一步」校验后再弹确认框，确认才提交；确认框取消回到填写框、输入保留）。主栏：金额块（`orderAmountFacts`：内容、金额、优惠、余额抵扣〔恒显示〕、应付、实收）、订单项（多于 1 项时）、支付记录（`RowList`）、「向渠道查单」Callout；右栏「详情」（`orderSideFacts`：用户链接、渠道、来源、下单时间、支付截止〔`deadlineLeft`「还剩 N 分钟」〕、开单原因、支付 / 取消 / 过期时间、取消原因）。订单列表、详情、动作三个文件用 `Orders.module.css`，不 import `Billing.module.css`。
- 渠道列写到具体支付方式：后端列表行与详情给 `method`（成功那笔收款的方式，没有为 null），支付尝试也给 `method`；`channelLabel` / `payChannel` 写成「渠道名 · 方式中文名」（`methodLabel`：alipay 支付宝、wxpay 微信支付、offline 线下收款，不认识的原样显示；线下与没有方式时只写渠道名）。
- 订单列表页头「人工开单」前有次要按钮「购买限制」，开 `PurchaseLimitsDialog.tsx`（读写 `v1/settings/purchase`，两个键整份提交，0 = 不限、0–50；前端校验 `model.ts` 的 `purchaseLimitErrors` 与后端同文案；查询键挂在 `['admin','billing']` 前缀下）。弹窗里写明只管用户端自助下单，人工开单与礼品卡兑换不受限。

- 订单列表对照 Xboard 重排（2026-11-03，用户：「订单页面不合理，以 Xboard 的使用体验为基准」第一步）：列是 订单号（后面带复制图标，点图标不进详情）/ 用户 / 类型（Tag，`orderKindLabel`）/ 套餐（`orderPlanText`，充值单「—」）/ 周期（`orderCycle`）/ 金额（可排序）/ 渠道 / 状态 / 创建时间（具体时间 `formatDateTime`，可排序；不再写「N 分钟」这种相对时间）。工具栏在状态分段后多一个「全部类型」下拉（`ORDER_KIND_FILTERS`，值是后端订单种类）。地址查询串：`k`（类型）、`sort`（`amount`，缺省不写＝按创建时间）、`dir`（`asc`，缺省不写＝降序），`parseOrderSort` / `nextOrderSort` 管解析与点表头（同列翻转，换列从大到小）。手机仍只留订单号与金额两列，「用户 · 内容」「状态」补在那两格里。没做周期筛选（周期在订单行 `order_items` 上，要联表，没有必要）。
- 订单列表的周期与渠道写法（2026-11-07，用户：「6 个月应该是半年」「支付渠道显示不要乱换行，要有章法」）：周期 `orderCycle` 月付 / 季付（3 个月）/ 半年付（6 个月）/ 年付（12 个月，或 1 年），其余写「N 个月」「N 年」，不再写「N × 月付」；订单详情、订单抽屉、用户详情的「内容」同走这个函数。渠道格 `channelLines` 固定两行：第一行渠道名、第二行支付方式（线下与没有方式时只有一行），各自单行省略号、悬停看全文（`Orders.module.css` 的 `.channelCell`），列宽 170，行高不再被长渠道名撑高。
- 订单详情整页的三块（2026-11-03，照 Xboard 订单弹窗的「基本信息 / 金额信息 / 时间信息」；`OrderPage.tsx`，纯函数 `model.ts` 的 `orderBasicFacts`、`orderTimeFacts`、`orderAmountFacts`）：单栏，不再有右栏。基本信息：订单号（可复制）、类型、周期（充值单没有）、用户（链到用户页）、渠道、来源、开单原因、取消原因；金额信息：内容、金额、优惠、余额抵扣、应付、实收，多项订单另有订单项；时间信息：下单、支付截止（待支付，带剩余时间）、支付、开通、取消、过期、最后更新（没发生的不列）；后面是支付记录与「向渠道查单」。守卫：`model.test.ts` 的「订单详情的三块」。
- 列表行末直接动作（2026-11-10 后台重做第三批）：待支付单最后一列「操作」给「标记已支付」（应付 > 0）与「取消」两个文字按钮（`Orders.module.css` 的 `.rowActs` / `.rowLink`，列宽 156，手机隐藏），格子自己拦住点击不进详情；点了由 `OrderActions.tsx` 的 `OrderRowDialogs` 先 `useOrder` 取详情（行上没有 `state_version` 与应付明细），再弹与详情页同一个 `CancelDialog` / `MarkPaidDialogs`；取回来发现不能做了就 Toast「订单状态已变化」并收起。其余状态的单这一格空着。
- 「独立节点」页签（2026-12-01，用户：「订单应该是所有订单，只是独立节点分栏可以单独看」）：`billing` 模块第二个页签 `nodes`，同一个 `OrdersTab`（`tab="nodes"`）固定按 `kind=node` 查、地址不写 `k`、不画类型下拉与页头三个按钮（迁移前订单、购买限制、人工开单），套餐列表头改「节点商品」；详情地址 `/billing/nodes/<id>`（`DETAIL_ROUTES` 登记了 `billing:nodes`），返回「独立节点订单」。「订单」页签照旧列全部订单（含节点购买单）。假后端 `KINDS` 与 Go `FilterKinds` 一致（含 `node`），种子有一张节点购买单。
- 表格一行一条（2026-11-09 后台 UI 第 1 批，用户：「后台看起来真的很费劲」）：订单列表 `fixedLayout`，各列定宽不换行；订单号列 236 宽（省略号 + 复制按钮），「人工」标签挪到类型列跟在种类后面；用户、套餐格一行省略并带悬停全文（`.ellipsisBlock`），周期、金额、渠道、状态、下单时间 `.oneLine`。加列或加宽列要在 1600 与 2560 宽重看一遍不换行。

> 从 `screens-admin-billing.md` 拆出，按路径单独加载，文字未改。
