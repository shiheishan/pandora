---
paths:
  - "panel/internal/module/payment/provider/**"
  - "panel/internal/module/payment/service/provider*"
  - "panel/internal/module/payment/service/providers*"
  - "panel/internal/module/payment/service/webhook*"
  - "panel/internal/module/payment/repo/providers*"
  - "panel/internal/module/payment/handler/admin*"
  - "panel/internal/module/payment/handler/ack*"
---

# 支付模块：各渠道与回调地址

- 易支付（EPay）约束：
  - 易支付的「支付类型」自由填写（2026-11-05 用户定，照 Xboard；迁移 00105 放宽了渠道表与意图、收款记录里的方式约束）：`ValidEpayMethod` 要求小写字母开头、只含小写字母、数字、下划线、至多一个点、至多 32 位，`offline` 保留；alipay、wxpay、qqpay 之外也可以是接 GMPay 这类自建 USDT 网关时的「币.链」选择器（`usdt.binance`、`usdt.polygon`，链名用 GMPay 里的网络名）。门户方式名称：`handler/dto.go` 的 `paymentMethodLabels` 认识的写中文名（含 `usdt.*`），不认识的回落成渠道显示名。后台配置与下单仍按渠道登记的类型严格过滤。
  - 下单照 Xboard 只给收银台地址（`submit.php`），用户端整页跳转过去，不在面板里画付款码（2026-11-05 用户定）：试过先走 `mapi.php` 拿原生付款码，对四家上游探测都拿不到（奈何桥拒绝，momo / 蚂蚁只给它们自己的收银页，黑马要域名加白），已撤掉。
  - 渠道顺序（00106 `sort_order`）：收银台与后台列表按 sort_order、code 升序；后台列表每行「上移 / 下移」调 `POST /v1/payment-providers/order`（重认证，body 为全部渠道代码，缺或多回 422，重排成 10、20、30…，审计 `payment_provider.reorder`）。新建渠道缺省 100 排最后。
  - 每渠道通知域名（00109 `notify_domain`，照 Xboard 的「通知域名」）：填了就用它拼这个渠道的回调地址（`notifyBaseFor`，CoinPayments 的验签候选也先放它），空 = 全局回调前缀；只收 `https://域名[:端口]`，不带路径，存小写；域名分工（domainrole）不为它登记，所以它必须是独立主机名（别和官网、订阅、通信域名同名），DNS、证书、nginx 由运维配。
  - 协议规范：金额为元单位十进制字符串（`money.FormatProvider`）；MD5 签名参数名 ASCII 升序拼接，末尾直接拼商户密钥（不做 URL 编码）；异步通知为 GET 请求，处理成功必须回纯文本 `success`；无渠道事件 ID，以 `trade_no:TRADE_STATUS` 合成幂等键。
- 加密货币渠道（#57，适配器在 `provider/btcpay`、`provider/coinpayments`，外部 HTTP 一律走 `internal/pkg/safehttp`）：
  - BTCPay Server（Greenfield）：凭据 = Store ID（商户号位）+ API Key（密钥位）+ Webhook 密钥，都封存。按人民币（`provider.FiatCurrency` = CNY，全系统只此一处写币种代码）建发票、跳 `checkoutLink`；人民币发票要商店的汇率源支持 CNY，属商店配置；Webhook 在 BTCPay 商店里配（后台渠道卡显示回调地址），`BTCPay-Sig: sha256=hex(HMAC-SHA256)` 常数时间比对，验签通过后按发票号回查，金额币种状态一律以回查为准。只有 `Settled` 且附加状态不是手动标记（`Marked`）或部分付款（`PaidPartial`，商店开了付款容差时出现）才算成功；`Expired` / `Invalid` 算失败；部分付款不算成功，留证据给后台线下处理。事件 ID = `发票号:状态[:MARKED|:PARTIAL]`。
  - CoinPayments（新版 v2 REST，`https://a-api.coinpayments.net`）：凭据 = Client ID + Client Secret。请求与回调同一种签名：`base64(HMAC-SHA256(secret, BOM + 方法 + 完整 URL + ClientID + 时间戳 + 请求体))`，回调还核对 `X-CoinPayments-Client` 与时间窗（±5 分钟），URL 用建发票时登记的回调地址（`NotifyURLs` 候选）。只有 `completed` 算成功；`cancelled` / `timedOut` / `deleted` 算失败；任一笔付款实收低于应收按待定（部分付款不算成功）。法币 ID 按 `provider.FiatCurrency` 从公开接口查，包级缓存 24 小时；查不到 CNY 时建单直接报错，不做换算。
  - 两个适配器都：渠道回传的法币币种须等于 `provider.FiatCurrency`、金额与意图一致，不符拒绝；不跟随跳转；Raw 与日志里不出现 API Key、密钥。
- Coinbase Commerce（2026-11-02，Xboard 自带网关里补的，适配器 `provider/coinbase`）：凭据 = API Key（密钥位）+ Webhook 共享密钥（Webhook 位），**没有商户号**（后台不画那一栏、校验不要求，`MerchantID` 为空）；接口地址留空用 `https://api.commerce.coinbase.com`。`POST /charges` 建 fixed_price charge（币种 CNY、metadata.outTradeNo = 商户单号），回 201，跳 `hosted_url`，`ProviderRef` = charge code（回调回查的 code 与之相同，沿用发票绑定）。Webhook 签名 `X-CC-Webhook-Signature` = hex(HMAC-SHA256(共享密钥, 原始请求体))，常数时间比对；**和 Xboard 的关键差别**：Xboard 凡验过签的事件（含 charge:created、pending）都当已付款，这里回调只当提醒，验签通过后按 code 回查 `GET /charges/<code>`，只有时间线最后一条是 COMPLETED 才算成功，EXPIRED / CANCELED 算失败，UNRESOLVED（少付、多付、迟付）、RESOLVED（人工处理过）、PENDING、NEW 都不自动入账；事件 ID = `code:最后状态`。Coinbase 没有按商户单号查 charge 的接口，`QueryPayment` 返回 `ErrNotSupported`。迁移 00083 放宽 adapter 的 CHECK（同时放进 mgate、alipay_f2f，后两个适配器还没做）。真实的 Coinbase 接口响应形状是照 Xboard 插件与 Coinbase Commerce 文档写的，没有对沙箱或真账号验证过。
- 回调地址（#43）：`notifyBase` 优先用 settings 的 `payment.notify_base_url`（后台 `GET/PUT /v1/payment-settings`，生产只收 https，`AllowPrivateHosts` 时也收 http），存的值不可用就回退站点地址（settings 的 `SiteURL`，后台可改的主域名）；回调地址 = 前缀 + `/v1/webhooks/payments/<渠道代码>`。验签候选 `notifyURLCandidates` = [当前前缀拼的, 再按 `SiteURLAliases` 逐个拼：当前主域名、改之前的那个、配置的]，去重；改前缀或改主域名前建的发票仍能验过。回调地址只进 CoinPayments 的签名（易支付按商户密钥签参数、BTCPay 按 Webhook 密钥签请求体，都不含地址），所以候选只在 CoinPayments 的 `adapterFor` 里算。回跳地址：门户传来的地址在任一别名下就用，否则当前站点的 `/#orders`。后台 `GET /v1/payment-settings` 的 `public_base_url` 回显当前生效的站点地址。
- 链上 USDT 页内显示（2026-11-05，用户：「USDT 页内显示」，支付宝、微信仍是新窗口收银台）：易支付适配器对方式以 `usdt` 开头的（GMPay / Epusdt 的易支付兼容入口 `submit.php`，它 302 到 `/pay/checkout-counter/<trade_id>`）由服务端替用户打开 submit.php（`epay/onchain.go` 的 `createOnChain`），再读它公开的 `/pay/checkout-counter-resp/<trade_id>`（无需签名）取收款地址、数量、链、到期时间（`provider.Display`），随 `CreateResponse.Display` 回给 order 的 `POST /orders/{id}/pay`（回包 `display`）。收银台地址与回调主机必须是配置的渠道主机，路径必须是 `/pay/checkout-counter/<id>`，否则拒收。`provider.Displayer` 让复用在途意图时重取一次（取不到不拦付款，用户端退回收银台地址）。意图的到期时间在回写时收紧到渠道锁定期限（约 10 分钟），过期后再点付款会新开一张意图（新建渠道订单、重新锁数量）。**不存 ProviderRef**：回调里的 `trade_no` 是不是 trade_id 没有真实收款验证过，存了对不上会整笔拒收；做过真实小额收款确认后再考虑存。回调、验签、查单与别的易支付渠道一样不变。

> 从 `module-payment.md` 拆出，按路径单独加载，文字未改。
