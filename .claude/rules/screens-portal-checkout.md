---
paths:
  - "panel/frontend/src/portal/screens/checkout/Confirm*"
  - "panel/frontend/src/portal/screens/checkout/Bill*"
  - "panel/frontend/src/portal/screens/checkout/Landing*"
  - "panel/frontend/src/portal/screens/checkout/Done*"
  - "panel/frontend/src/portal/screens/checkout/NodeCheckout*"
  - "panel/frontend/src/portal/screens/checkout/model*"
  - "panel/frontend/src/portal/screens/checkout/copy*"
  - "panel/frontend/src/portal/screens/checkout/result-copy*"
  - "panel/frontend/src/portal/screens/checkout/index*"
  - "panel/frontend/src/portal/screens/common/quote*"
  - "panel/frontend/src/portal/screens/common/landings*"
  - "panel/frontend/src/portal/screens/common/purchase*"
  - "panel/frontend/src/portal/screens/common/intent*"
---

# 门户 · 确认页与下单

- 确认页按样稿 v5 `#p-checkout` 是两栏（959 以下一栏）：左栏「这一份」小卡（续费 / 新买 / 叠加 / 重置，`copy.item`）或「现在 → 换成」（换套餐，`copy.swap`）、会发生什么、买多久、算式、起名、提示、退路；右栏账单卡（`checkout/Bill.tsx`）依次是明细（「原套餐没用完的部分」可展开「怎么算的」）、优惠码、余额开关、要付多少、付款方式（复用 `common/PayFlow.tsx` 的 `PayMethodPicker` / `pickMethod`，不另写）、主按钮。测试按整段文字匹配的几句（`#pay-summary`、算式、会发生什么的每一行、每条提示）各自单独成一个元素。
- 换套餐的「原套餐没用完的部分」照 Go `order/service/proration.go`（审计 #3）：原份是订阅套餐时本期（按月重置的是本月）那一段取剩余天数与剩余流量里少的、后面的月份按天数（11-14 起；`credit_detail` 的流量两项是主行的剩余与上限，为 0 表示不限流量，只按天数；送的天数不算钱），「怎么算的」按月重置写「本月这段按天数和流量里少的那项算、后面的月份按天数算」，「流量用得比天数快」的提醒不给按月重置的；一次性取剩余天数与剩余流量（上限不含送的）里少的那个，永久的只看流量；比例与钱都向下截断。「怎么算的」按原份种类写（`checkout/copy.ts`），mock 的 `creditOf` 同口径。换套餐的会发生什么写「每期流量 A → B」（审计 #15）；重置的「重置后能用」是上限 + 送的（送的流量重置后保留）。
- 转过来的套餐换套餐（11-23）：报价行 `credit_detail.estimated` 为真时「怎么算的」开头写「是转过来的、没有付款记录，这期按现在的价钱估为 ¥x」；`extend_days > 0`（抵扣比新价多，多出的折成天数、不退钱，`period_end` 已含）时提示里加一条「多出的折成 N 天，加在新到期日的后面」。估出的抵扣超过新价被封顶时（`credit_detail.worth` > `credit`），算式写算出的 worth 并说明「只抵到新价」；封顶又折不成天数（换去一次性）时提示写「多出的 ¥x 不退，也折不成天数」。字段与 Go `quoteRowResponse` 同形、必填，mock 恒 false / 0。
- 金额全取报价接口（`common/quote.ts`）：余额开关默认打开，只在 `with_balance` / `without_balance` 两组数之间切换；Forced 锁成打开；Kept 时紧挨金额写「最低要付 ¥1.00，所以这次余额只用 ¥x」；只有换套餐抵扣后 ≤ ¥0.99 的零头免掉（`small_due` + `waived`，结果页写「零头 ¥0.xx 已免」）；其余用尽余额还差的低于最低额时 `below_minimum` 为真：余额行锁成「已全用上」，按钮置灰「余额不够，先充值再来」，写明还差多少、在线付款最少多少，给钱包入口（后端下单 422）。用过的优惠码记在地址 `?coupon=`，充值回来还在。文字在 `checkout/copy.ts`
- 建单带 `as_of` 与 `expect {total, balance_applied, payable}`，`use_balance` 传这一档用掉的余额；409 `quote_changed` 重新报价并标「已更新」，用户再点时请求体变了、按指纹换新幂等键；409 `order_pending`（`fields.order_id`）给「取消它 / 去付款」，那张已超过付款期限（`fields.lapsed` 为 `"true"`，`common/quote.ts` 的 `refusalOf`）时只给「取消它」；付款页发起支付回 409 `order_lapsed` 时给「取消这张单，重新下单」，取消后回选购页（`isPaymentLapsed`）。这几个码（含下面的 `payment_in_progress`）都登记在 core 的 `SERVER_ERROR_CODES`，一律按码与 fields 认，不匹配文案；409 `conflict` 且 `fields.reason` 为 `price_gone`（所选价格刚下架：续费 `ErrRenewPriceGone`、新购 `ErrPriceArchived`，Go 常量 `catalog.ReasonPriceGone`，`purchaseRefusal` 按它认、不按文案）时，确认页清掉所选档、连订阅一起重拉报价（默认落到同周期在售价格），账单里标「原价格已调整」并给一句说明，用户看过金额再点一次
- 完成页（`#/checkout/done/<订单>`，付完后 8 秒自动带去我的套餐复制链接（`common/Result.tsx` 的 `autoGo`，只有确认页的完成页开；主按钮「立即使用」，用户 11-05 要求，叫法守卫禁「订阅」所以不叫「立即订阅」），`common/Result.tsx`，560 宽居中，「发生了什么」h3 紧跟 ul）分「发生了什么 / 你要做的 / 没变的」；新买一份把新链接与「添加到 App」放最上面。落到哪一份按订单详情的 `subscription_id` 认（`result-copy.ts` 的 `doneSub`；履约后才有，新购没履约时不猜，续费等先用地址里的 `sub`）。换套餐的「在 App 里点一次更新」旁边给 `common/UpdateHelp.tsx` 的链接，去帮助中心这台设备那一段
- 下单幂等键按请求体指纹复用：双击、失败重试、关掉支付弹窗后再点都回放同一张订单，改了任何参数才换新键。
- 刚下的待支付单记住 30 分钟（确认页是跨页面的 `checkout/model.ts` 的 `placedOrders`，指纹去掉 as_of / expect；充值是 `usePlacedOrder`）：同样的意图再点时先 `recallPayable` 问一次还能不能付，能付就重开它的付款、不下第二张（否则余额冻结两次）；已取消、超时或付掉就 `forget()` 按新请求下单。
- 确认页 `?reset=<一份>`（`model.ts` 的 `reset` 目标）：报价 `action: 'reset'`，建单 `POST v1/me/subscriptions/{id}/traffic-reset`（幂等 `order_create`，体只有余额 / 优惠码 / as_of / expect），没有「买多久」；完成页 `k=reset`。
- 确认页 `?boost=<一份>[&tier=<字节>]`（`model.ts` 的 `boost` 目标，2026-11-08）：只订阅套餐、生效中的一份；报价 `action: 'boost'`，每档一行（`boost_bytes` 在行上，没有价格档，档位的键是 `price_id ?? boost_bytes`，`Confirm.tsx` 的 `keyOf`），「加多少」代替「买多久」，按字节从小到大排；建单 `POST v1/me/subscriptions/{id}/boost`（体 `boost_bytes` + 余额 / as_of / expect，幂等 `order_create`）；永远按原价、不收券、报价请求不带券码（确认页不显示优惠码）；完成页 `k=boost`（`stack` 参数带加上的字节）。订单种类多 `boost`（标题取 `item_name`「流量加油包 · 套餐名」，图标 plus，「重新下单」回 `?boost=`）。
- 买套餐先选落点（10-16）：`#/checkout?plan=<套餐>` 有份时显示 `checkout/Landing.tsx` 的 `LandingChooser`，选项来自 `GET v1/me/checkout/landings?plan_id=`（`common/landings.ts`），不预选；`model.ts` 的 `landingChoice` 决定：只有一个可选项且没有置灰项时 replace 跳过去（`landingHref`），否则全部列出；落点接口 409（套餐关了新购）原话显示加「去选购」。
- 每人份数上限（后台「购买限制」）：到了上限时落点里另开一份那项带 `disabled_reason`，`ChoiceList` 的 `disabled` 置灰、说明行写原话；一个可选项都没有时标题换成「{套餐名}现在不能再开一份」并给「去我的套餐」。确认页报价回 409 `subscription_limit_reached`（`common/quote.ts` 的 `isSubscriptionLimit`）时显示「不能再开一份了」+ 原话 +「去我的套餐」，不当「价格加载失败」。
- 叠加（一次性同款）：`#/checkout?stack=<一份>`，报价 `action: 'stack'`，建单 `POST v1/me/subscriptions/{id}/stack`（幂等 `subscription_stack_create`，体 `price_id / use_balance / coupon_code / as_of / expect`）；订单 `kind=stack`，标题「叠加 · 套餐名」，完成页 `k=stack`「叠加好了」。一次性套餐的报价行带 `validity_days`（null = 永久），到期写「永久有效」不写日期。订单种类只有 new / renewal / topup / upgrade / stack / traffic_reset / boost。
- 确认页压短（2026-11-09，用户「支付页面拉太长了太复杂」，六条用户都同意）：
  - 「会发生什么」只有换套餐、有份时另开一份单独成框放左栏（`copy.ts` 的 `boxed`）；续费、第一份新买、叠加、重置、加油包是一句话放在账单顶部（仍是 `#what-happens` 下各自一个 `<p>`，浏览器用例按整句匹配不受影响）。
  - 「买多久」每档一行（档名 + 价钱），不写到哪天；只有换套餐在档旁写算式（`tierNote`）。
  - 账单不重复别处已有的：续费不列「到期日」行（那句里有），新买不列「流量」行（小卡里有）。
  - 付款方式仍是两步（11-05 的规矩，用户 11-09 选「保留两步，压紧」）：渠道卡两列、不画单选圆点、选中描边加浅底，类型胶囊紧跟其下，「选支付类型」只给读屏。钱包充值、订单页弹层同一个组件。
  - 续费、重置、加油包的提示收进「说明」折叠（`foldNotes`）；换套餐的提示照旧展开。
  - 959 以下主按钮（`#btn-submit`，外包 `.payBar`）固定在底部标签栏上方（bottom 84），页面底部留 62px。

> 从 `screens-portal-payment.md` 拆出，按路径单独加载，文字未改。
