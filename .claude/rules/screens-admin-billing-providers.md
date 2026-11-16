---
paths:
  - "panel/frontend/src/admin/screens/billing/ProvidersTab*"
  - "panel/frontend/src/admin/screens/billing/ProviderDialog*"
  - "panel/frontend/src/admin/screens/billing/ProviderFields*"
  - "panel/frontend/src/admin/screens/billing/CallbackBaseCard*"
---

# 后台 · 订单与收款：支付渠道

- 支付渠道是装盒的表格（样稿 admin-v4）：「新建渠道」经 `PageActions` 进页头；顶部一行统计由前端从列表算（`providerStats`：在线渠道、收新单中、已停用或暂停、未配置凭据，不含 offline）；列为渠道（名称、编码、类型 `providerKind`、状态标签 `providerTags`〔收新单中 / 已停止新单 / 已完全停用、未配置凭据、未配置 Webhook 密钥〕、说明 `providerNote`〔最低付款、手续费、最近回调〕、支付方式、回调地址）/ 今日成交（接口的 `today`，一个金额，没有笔数）/ 成功率 / 操作。开关「收单」只动 `accepting_new`（关 = 结账页不再显示、进行中的回调照常）；行内「停用」是完全停用，才动 `enabled`，都要过确认框（关开关的确认框叫「暂停收新单」，「停用」一词只留给完全停用；开、关的正文写明结账页最多 5 分钟内跟上，与「?」帮助同口径）。系统内置的 `offline` 渠道只读，不给开关、不能编辑（`model.ts` 的 `isOffline` / `toggleBody`）。可编辑的渠道点整行打开编辑。「回调地址」卡设计稿没画，但它是唯一配置回调前缀的地方，保留在表格下方。
- 新建 / 编辑渠道（`ProviderDialog.tsx`）对易支付、BTCPay Server、CoinPayments 三类在线渠道（`isEditableProvider`、`PROVIDER_ADAPTERS`）：新建时先选类型（`switchAdapter` 换类型保留编码、最低额与手续费），只有易支付有下单 / 查询路径与「支付类型」（自由填写的文本框，逗号分隔，`parseMethods` / `setMethodsText` / `isMethodCode`，写法与后端 `ValidEpayMethod` 同口径；默认方式取第一个或已选的那个）；凭据位的标签随类型（`credentialLabels`：商户号与密钥 / Store ID 与 API Key / Client ID 与 Client Secret），BTCPay、Coinbase 另有 Webhook 密钥；**商户号、密钥、Webhook 密钥照 Xboard 回显**（2026-11-05 用户定：列表接口返回明文、编辑弹窗打开就填好、新建与编辑都必填不许清空、不加二次认证与审计护栏；仍不进日志与审计快照），CoinPayments 的地址可留空（后端用官方地址）。类型相关的说明在 `ProviderFields.tsx`。code 与类型建后不可改（PUT 请求体不带这两个键）；「最低付款额（元）」写进渠道 config 的 `min_amount`（分，范围 0.01–1000 元，默认 1.00，`parseMinAmount`），低于它的在线支付不发起，线下收款与赠送不受限，卡片备注里也写出来；留空 = 请求体不带 `min_amount`（后端：编辑保留原值、新建按 ¥1.00），前端从不发 0，说明文字随新建 / 编辑写「留空按默认」/「留空表示不改」（`minAmountHint`）；商户号与密钥只写不读，列表只有 `has_credentials`，编辑留空 = 不改；新建的渠道是「已启用、暂停收新单」，在卡片上打开收单才进结账页。后台改动在用户端结账页最多 5 分钟后生效（各网关的渠道缓存），写在「?」帮助与编辑弹窗里。
- 用户手续费（00042）：每个在线渠道「固定（元）+ 比例（%）」，请求体 `fee_fixed` 是分、`fee_percent` 是字符串（`parseFeeFixed` / `parseFeePercent`），两项都 0 = 不收；卡片备注写「向用户加收 x% + ¥y」（`feeLabel`）。订单详情的支付记录在金额后写「含手续费 ¥x」（`surcharge_amount`）。
- 回调地址：渠道卡显示该渠道的 `notify_url`；「回调地址」卡（`CallbackBaseCard.tsx`，`GET/PUT v1/payment-settings`，PUT 要近期重认证、不带幂等键）读写前缀，留空用站点地址。

> 从 `screens-admin-billing.md` 拆出，按路径单独加载，文字未改。
