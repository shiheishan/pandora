---
paths:
  - "panel/frontend/src/portal/screens/checkout/**"
  - "panel/frontend/src/portal/screens/orders/**"
  - "panel/frontend/src/portal/screens/wallet/**"
  - "panel/frontend/src/portal/screens/common/**"
---

# 门户 · 下单、支付与订单

> 按路径拆出的小节（碰到对应源码才加载；改这些页面前先读对应文件）：
> - 确认页（报价、建单、落点、叠加、重置、加油包、压短）→ `screens-portal-checkout.md`（`checkout/Confirm*`、`Bill*`、`Landing*`、`model*`、`common/quote*`、`landings*`、`purchase*`）
> - 付款页（发起支付、重试、收银台、手续费、最低付款额、链上 USDT）→ `screens-portal-pay.md`（`checkout/Pay*`、`common/PayFlow*`、`payRetry*`、`OnChainPay*`、`fee*`、`catalog*`）
> - 订单页、钱包、充值、礼品卡 → `screens-portal-orders-wallet.md`（`orders/**`、`wallet/**`、`common/orders*`）

- 手机确认页的账单必须是普通文档流（`position: static` 的媒体规则放在桌面 `.bill` 规则之后，避免被覆盖）；余额开关、优惠码、明细展开与名字候选的操作区至少 44px。桌面账单仍吸顶。
- 确认页的意图由地址决定（`checkout/model.ts` 的 `parseTarget`，地址见 screens-portal.md）；入口页只拼地址不判模式。
- 订单状态只用库里的 5 态（`00013_order.sql`：pending_payment / paid / fulfilled / cancelled / expired）；不做退款，没有 refunded / partially_refunded，也没有 draft / processing（传了后端回 400）。发起过支付等回调的单仍是 pending_payment（看 `has_payment_intent`），待支付卡片只取 pending_payment。
- 没有会员折扣、没有币种（10-16 删）：报价行 `total = subtotal − discount − credit`，`discount` 只含券；订单行 / 详情 / 建单 / 充值响应都没有 `currency`、`member_discount_amount`，金额一律 `formatMoney(分)`。流量重置（`target.kind === 'reset'`）永远按原价：确认页不显示优惠码输入，报价与建单都不带券码（用户 10-14 定）。
