---
paths:
  - "panel/frontend/src/admin/screens/billing/**"
---

# 后台 · 订单与收款
> 按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 支付渠道表格、新建 / 编辑渠道、用户手续费、回调地址 → `screens-admin-billing-providers.md`（`billing/ProvidersTab*`、`ProviderDialog*`、`ProviderFields*`、`CallbackBaseCard*`）
> - 人工开单：落点选择、最低付款额、浏览器用例 → `screens-admin-billing-manual-order.md`（`billing/ManualOrder*`、`PlacementPicker*`、`placement*`）
> - 订单列表与详情、取消原因、渠道列、行末动作 → `screens-admin-billing-orders.md`（`billing/OrdersTab*`、`OrderPage*`、`OrderActions*`、`PurchaseLimitsDialog*`）

- 保留规则 6：页签「待处理到账」（代码里仍叫 late / arrears，后端叫挂账 suspense）——订单取消后才到账、续费或变更时订阅已结束、超额扣款，是平台欠用户的钱；「转入余额」是贷记。不要改回「欠费 / 催缴」的语义。界面文案一律写「待处理到账」，不写「挂账」。
  - 默认只看待处理（`lateFilterOf` / `lateFilterQuery`：地址不带 `s` 即待处理，「全部」写 `s=all`）；右上「待处理合计」只用接口的 `pending_amount`（只有人民币，一个数）。设计稿的「N 笔 · 最久 N 天」没有接口，不做。

- 枚举只收库里的取值（`schemas.ts`）：订单 5 态（不做退款，没有退款态，支付记录也没有 refunds 与失败原因）、类型 6 种 new / renewal / upgrade / topup / traffic_reset / stack（换套餐不论补差退差都是 upgrade；`traffic_reset` 是用户端买的流量重置；没有流量包 addon）、支付意图 requires_action / succeeded / cancelled / expired、收款只有 succeeded、挂账 suspense / applied；后端不回的键（organization_id、tax_amount、行的 product_id）不写进 schema。
- 取消订单、标记已支付的失败文案（凭证号重复、订阅已结束款项进挂账都回 409）是后端中文原文，经 `useFailure` 原样 Toast，不要按状态码改写。
- 会改用户余额或订阅的写（标记已支付、向渠道查单补记、人工开单、转入余额）成功后，除了 `useInvalidateBilling` 还要调 `users/api.ts` 的 `useInvalidateUsers`。
- 「向渠道查单」只对发起过支付的待支付订单出现（`canQueryChannel`：`provider_code` 非空且非 offline）；查单与取消不挂 reauth，人工开单与标记已支付挂 reauth。

- 只有人民币（10-16）：schema、页面、假后端都没有 `currency` / `currencies`，`formatMoney` 只传一个参数；收入调整不按币种筛。
- 订单详情的 `discount_amount` 是全部减免（券与赠送），没有会员折扣。
