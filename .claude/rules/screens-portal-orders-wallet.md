---
paths:
  - "panel/frontend/src/portal/screens/orders/**"
  - "panel/frontend/src/portal/screens/wallet/**"
  - "panel/frontend/src/portal/screens/common/orders*"
---

# 门户 · 订单页与钱包

- 订单页（10-16 样稿）：
  - 待支付卡置顶（`orders/Pending.tsx`）：与外框侧栏待支付数同一个查询（`portal/queries.ts` 的 `PENDING_ORDERS_KEY`，`common/orders.ts` 的 `useOpenOrders` 只换 select；schema 与键只在 queries.ts 定义一份，common/orders.ts 转出）。头一行「待支付 N 笔 · 30 分钟内不付会自动取消」（N = `counts.open`），卡上倒计时「N 分钟后自动取消」每 30 秒重算；动作「去支付」、发起过支付才有的「我已支付，刷新状态」、`cancellable` 才有的「取消订单」。取消确认写明退回什么（`cancelBody`：用过的优惠码、冻结的余额各自写，都没有写「这张单作废，没有扣钱」）。
  - 已结束：筛选「全部 / 已支付 / 已取消」带计数（`counts`，不受当前筛选影响）、按下单月份分组（组头写该月已加载行里已支付的合计或「无支付」）、「显示更早的订单（还有 N 笔）」每次多取 6 条，不用分页器；从没下过单只写「还没有订单」与「去选购套餐」，不画筛选条。
  - 展开由地址驱动（`#/orders/<id>`，点行切换用 replace），不在已加载列表里时单独成卡；`?paid=1` 弹支付确认（3 秒轮询、最多 2 分钟），关掉后抹掉 paid。
  - 收据（`orders/Receipt.tsx`，数据由 `common/orders.ts` 的 `orderReceipt` 给）：第一行结果（「已续上 / 已开通，有效期至 …」等；后端取消原因只认 user_cancelled / expired / plan_archived，认不出的英文码写「已取消」，后台写的中文原因照写）；金额行「原价 / 优惠（券码）/ 用了余额 / 实付」。「实付」是渠道实收（`payments` 合计，与完成页 `paidText` 同口径），不用 `paid_amount`（库里恒等于订单总额、含余额那部分），全部用余额付写「全部用余额」；换套餐单（upgrade）的总额里扣了原套餐没用完的部分、详情里没有这一项，前端不用差值去算：写「订单金额 = total_amount」，优惠只作「其中优惠」说明，再列余额与实付；取消 / 超时的单写「用了余额（已退回）」，待支付写「还要付」。下面是支付记录（付款方式的叫法、时间、成功、金额）、订单号与「复制」、「对这笔订单有疑问？提交工单 →」。
- 钱包（10-16 样稿）：余额主卡（kit `Hero`：大号金额、「充值」「兑换卡」）；余额记录按月分组、不算月度合计（只拿得到最近 100 条），先显示 8 条、「显示全部 N 条」。每行标题按 kind（`wallet/model.ts` 的 `ledgerView`），副行只写时间加按 kind 的固定短语（下单用余额「结账时先用余额」、取消退回「订单没付成，余额退回」、换套餐退回「差额退回」、礼品卡「兑换余额卡」），**不显示后端 memo**（那是对账用的原话，带「剩余价值」、原因码 user_cancelled 等），只有人工调整（`balance_adjusted`）显示 memo（管理员填的原因）；挂账类流水按保留规则 6 称「待处理到账转入」（界面不写「挂账」）。最下面「兑换过的卡」（`GET v1/me/gift-cards`）。
- 充值是钱包页上的弹层（`wallet/Topup.tsx`，样稿 `#sh-topup`）：大号金额、¥50 / 100 / 200 / 500 / 其他、「最少 ¥X，单次最多 ¥50,000」（X 取 ¥1 与各方式最低额里最小的两者较大的；一个方式都付不了当前金额时主按钮灰着写「至少充 ¥X」）、付款方式（`PayMethodPicker`，手续费按停手 300 毫秒后的金额报价）、按钮「充值 ¥金额」；建单 `POST v1/me/topups`（响应 200 不是 201）成功后充值弹层收起、付款弹层接上。
- 礼品卡兑换是钱包页上的两步弹层（`wallet/Redeem.tsx` 的 `RedeemSheet`）：地址 `#/wallet/redeem` 直接打开它（我的套餐「有卡？去兑换」与外部链接在用），关掉回 `#/wallet`（replace）；第一步输卡号「兑换」（先 preview），第二步标题是 preview 的 `placement.question`（多于一个选项时）或「兑换这张卡」，卡面写卡种（`giftKind`）、`giftFace`、卡号；选项与默认值来自 preview 的 `placement`，没有默认值时按钮置灰「先选一种用法」，兑换带 `choice`（幂等 `gift_card_redeem`），可「换一张卡」回第一步。成功后失效整个 `['portal']` 前缀，地址换成 `#/wallet/redeem/done`（replace）整页显示结果（`RedeemResult`）；完成页按选定的用法自己写，不显示服务端 summary（话术里有「订阅」等词）。直接打开 `#/wallet/redeem/done`（没有结果）时当作 `#/wallet/redeem`。
- 礼品卡落点（`wallet/model.ts`）：套餐卡是一次性套餐时，同款生效中的那份给「叠加到…」（`stack`）；`new_permanent` 为真写「永久有效」、不写到期日；卡面一次性写「套餐名 · 一次性 · 有效 N 天 / 永久有效」。送流量的卡（`traffic_bytes`）与加时长、重置一样必须落在一份在用的套餐上（Go `grant` 的 needsSub），没有就不能兑；送的流量按时间的套餐只在本期有效、一次性加到总量上，话术照这个写。
- 订单列表行（2026-11-09 用户端 UI A 批）：副行写「时间 · 单号 ····末 6 位」，完整单号悬停可见、在展开的收据里可复制；待支付卡与「迁移前的订单」仍显示完整单号（那里没有收据可展开）。

> 从 `screens-portal-payment.md` 拆出，按路径单独加载，文字未改。
