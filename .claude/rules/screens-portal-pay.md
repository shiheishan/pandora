---
paths:
  - "panel/frontend/src/portal/screens/checkout/Pay*"
  - "panel/frontend/src/portal/screens/common/PayFlow*"
  - "panel/frontend/src/portal/screens/common/payRetry*"
  - "panel/frontend/src/portal/screens/common/OnChainPay*"
  - "panel/frontend/src/portal/screens/common/onchain*"
  - "panel/frontend/src/portal/screens/common/order-query*"
  - "panel/frontend/src/portal/screens/common/fee*"
  - "panel/frontend/src/portal/screens/common/catalog*"
  - "panel/frontend/src/portal/screens/common/qr*"
---

# 门户 · 付款

- 付款是一页（`#/checkout/pay/<订单>`，`common/PayFlow.tsx` 的 `PayPanel`，订单页与钱包的弹层也用它）：照 Xboard 跳转收银台（2026-11-05 用户定：不在面板里画二维码，且要开新窗口、本页不离开）：拿到收银台地址就自动 `window.open` 新窗口（每张单只自动开一次，`jumpedOrders`），被浏览器拦了点主按钮「前往支付宝付款」（`target=_blank`）；收银台页面自己有码或拉起 App，手机电脑一样；3 秒查一次订单，付完自动去完成页，没更新再点「我已付款」（`POST v1/orders/{id}/query`）。订单页与钱包的弹层是 kit 的 `Sheet`（`PaymentModal`）：订单页「去支付」先进 `choose`（标题「去支付」：订单名与单号、应付，`PayMethodPicker` 选方式，按钮「去支付 ¥所选方式的合计（含手续费）」，有余额时下面是「改用余额付」，最下面「稍后支付」），选完进付款面板。付款方式单选行（样稿 `.pays`）只有一份：`PayFlow.tsx` 的 `PayMethodPicker` + `pickMethod`（钱包充值与订单页共用；支付宝 / 微信支付用品牌色「支 / 微」小方块 `MethodMark`，其余渠道用通用卡片图标）。
- iOS（`PayFlow.tsx` 的 `isIOSBrowser`，含伪装成 Mac 的 iPadOS，2026-11-26 微信支付在 iOS 26 Safari 跳不过去）：异步返回后的 `window.open` 会被当弹窗拦，所以 iOS 不自动开收银台，页面显示主按钮，点击里用 `location.assign` 整页跳转（回跳地址 `payReturnUrl` 会回到订单页 `?paid=1`，不靠旧页等结果）；提示文案随之改为「付完会自动回到这里」。其余平台不变。守卫 `checkout.test.ts`。
- 发起支付失败怎么办在 `common/payRetry.ts`（`payFailureAction` / `afterOrderCheck`），`PayPanel` 按它做：
  - 409 `payment_in_progress`（同一张单上一次还在去渠道建单）：不 `forget`、不调 `onUnpayable`，显示「正在发起支付，请稍候…」，按 `PAY_IN_PROGRESS_BACKOFF_MS`（2/5/10 秒，合计 17 秒，要盖过后端建单最长 15 秒）自动重发，最多 `PAY_IN_PROGRESS_MAX_RETRIES`（3）次，用完显示错误加「重试」；定时器卸载时清掉。
  - 409 `conflict`（这次发起被新的发起取代，或订单状态变了）：先 `order.refetch()`；仍是 pending_payment 就写「这次付款已被新的发起取代，请重试。」并给「重试」，不是待付才调 `onUnpayable`（`forget`）；刷新失败只显示错误加「重试」。
  - 409 `order_lapsed`：调 `onUnpayable`。
  - 409 `below_method_minimum`（应付低于所选方式的最低额）：只显示后端原话，不刷新订单、不给「重试」，靠「换个付款方式」；必须排在 `conflict` 前面判（守卫 `payRetry.test.ts`）。
- 去收银台只做顶层 GET 导航：POST 跳转要自动提交表单，会被入口页 CSP 的 `form-action 'self'` 拦下。支付成功后失效 `['portal']` 前缀下全部查询。
- 「我已支付，刷新状态」（`POST v1/orders/{id}/query`）只对发起过支付（行上 `has_payment_intent`）的单显示，不带幂等键；结果归成已到账 / 渠道尚未确认 / 查询失败三种（订单已关闭才到账的钱也算已到账、引导提工单），显示在待支付卡下面的结果条里，到账另弹 toast。
- 支付手续费（00042）：渠道可向用户加收「固定 + 比例」手续费，用余额付不收。三处选付款方式（确认页、订单页弹窗 `Choose`、钱包充值）都用 `usePaymentMethods(应付分)` 取带 `fee` / `total` 的方式列表，文字统一走 `common/fee.ts`（`feeLine`、`feeRule`、`minLine`）；付款面板显示发起支付回来的 `amount`（含手续费）并在下面写「含手续费 ¥x，订单 ¥y」（`surchargeNote`）。订单的应付、总额与完成页的「付了多少」不含手续费。
- 付款方式各有最低付款额（`GET v1/payment-methods` 每项的 `min_amount`，分）：报价与建单按所有方式里最小的判（报价的 `min_payment`，`below_minimum` 那套），发起支付按所选方式判。三处选付款方式（确认页 `Bill`、订单页弹层 `Choose`、钱包充值）都把应付（不含手续费）传给 `PayMethodPicker` 的 `amount` 与 `pickMethod` 的第三参数：付不了的方式置灰、不可点、小字写「这个付款方式最低 ¥X」（`minLine`），默认选第一个付得了的；确认页 keptNote 只列付得了的方式（`usableMethods`）；订单页弹层一个都付不了时写「这张单的金额低于现在所有付款方式的最低额……改用余额付」。
- 链上 USDT 页内显示（2026-11-05）：`pay` 回包带 `display`（地址、数量字符串、币种、链、到期时间、是否已过期）时，`PayPanel` 不开收银台窗口，改画 `common/OnChainPay.tsx`：链名、转账数量与地址（各带复制按钮）、倒计时、数量与网络提醒、币安提现手续费提醒（「金额以币安提现页显示的为准」，不写具体数字，会变；没拿到 display 时退回 `fee.ts` 的 `usdtTransferNote` 一句话）、「在收银台页面打开」备用入口；过期后只剩「重新获取收款信息」（再发一次 pay，后端新开意图）。到账靠订单轮询（回调入账），不在页内判断。纯函数在 `common/onchain.ts`（配单测）。假后端 `dev/mock/portal/catalog.ts` 加了 `epay-usdt` 的 `usdt.polygon`，`checkout.ts` 的 pay 对它回假 display。

> 从 `screens-portal-payment.md` 拆出，按路径单独加载，文字未改。
