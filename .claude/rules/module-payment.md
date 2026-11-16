---
paths:
  - "panel/internal/module/payment/**"
---

# 支付与渠道模块

> 按路径拆出的小节（碰到对应源码才加载；改这些功能前先读对应文件）：
> - 各渠道（易支付、BTCPay、CoinPayments、Coinbase Commerce、链上 USDT）与回调地址 → `module-payment-providers.md`（`payment/provider/**`、`service/provider*`、`providers*`、`webhook*`）
> - 订单不可付时的挂账（已释放订单、迟到款重买、原路退款、归档）→ `module-payment-late.md`（`service/late*`、`archived*`、`repo/late*`）

- 用户手续费（#15，代码里叫 surcharge，区别于渠道成本 `Fee`）：
  - 每个在线渠道「固定 + 比例」（`fee_fixed` 元、`fee_percent` 百分比），缺省 0；线下渠道库里 CHECK 不许设。公式 `Surcharge(应付) = 应付 × 比例 / 100 + 固定`，向上取整到分（`service/surcharge.go`）。
  - 发起支付时意图金额 = 订单应付 + surcharge，`surcharge_amount` 记在意图和收款上；最低付款额按应付判断。入账时 `SettleInput.Amount = 实收 − surcharge`（等于订单应付，订单那边的核对不变），`SettleInput.Surcharge` 交给账本单独贷记 `platform_revenue / payment_surcharge`，不计入佣金基数、不改订单总额。
  - 迟到进挂账时只有 `实收 − surcharge` 进 `late_payment_suspense` 和挂账案金额（以后转余额只转这部分），surcharge 照记手续费收入。
  - 门户 `GET /v1/payment-methods?amount=<分>` 每种方式带这张单的 `fee` 与 `total`；用余额付不收手续费。
- 最低付款额两套口径（报告 2.1-1）：报价、建单、后台开单预览按「启用且收新单的在线渠道里最小的 `min_amount`」判能不能下单（`MinPayment` / `repo.MinAcceptingAmount`，线下渠道不算）；发起支付 `BeginIntent` 按所选渠道判（按订单应付、不含手续费），低于回 409 `below_method_minimum`（`errBelowMethodMinimum`：「这个付款方式最低付 ¥X，请换一种付款方式」）。用独立码而不是普通 `conflict`：门户对普通 409 会刷新订单、仍待付就报「被新的发起取代」让用户重试。`GET /v1/payment-methods` 每种方式恒带 `min_amount`（分），门户据此把付不了的方式置灰。
- 发起支付两段式（`intent.go`），渠道调用不在数据库事务里：
  - `BeginIntent` 在调用方事务里（order.Pay 持订单行锁）：校验、锁在途意图；同渠道同方式同金额、未过期且已建好收银台的直接复用；另一张**占位意图**（`requires_action` 且 `redirect_url = ''`）建单还不到 `intentCreatingWindow`（30 秒）时回 409 `payment_in_progress`（「支付正在发起，请稍候」，订单仍可付，前端退避重发）；其余在途意图作废，插一条新的占位意图。不调渠道。
  - 「建单中」一律按库时钟判断：`payment_intents` 的 `created_at` / `updated_at` 由库默认值 `now()` 写（`InsertIntent` 不传；PG 的 `now()` 是 BeginIntent 那笔事务开始的时刻，比插入早毫秒级），窗口在 SQL 里比（`repo.IntentCreatedWithin`），不拿应用机时钟和库里的时间比。`TestBeginIntentWindowUsesDBClock` 断言 `created_at = now()` 并把应用时钟拨慢 5 分钟来钉这两点。
  - 调用方提交后，`CompleteIntent` 在事务外调渠道 `CreatePayment`，再开短事务按 `WHERE status = requires_action AND redirect_url = ''` 回写收银台信息和 `provider_ref`。
    - 入口断言不在事务里：`pkgtx.InTx(ctx)`（只在 `tx.Manager.Do` 回调里为真；测试的 `testkit.TxCtx` 不算）为真时记 Error、回 `internal_error`，不联网。
    - 总时长 `completeIntentBudget` 15 秒 = 渠道 12 秒 + 落库 `completeIntentPersistTimeout` 3 秒。必须低于 nginx 的 `proxy_read_timeout`（20 秒，`deploy/nginx-pandora.conf`）和面板请求超时：否则 nginx 先给用户回 504，用户以为失败再点，后端这次其实建好了，白白多出一张作废的发票。`safehttp.Timeout` 单请求 6 秒，CoinPayments 冷缓存（先查法币 ID 再建发票）两次请求也在 12 秒内。
    - 0 行 = 占位已被作废（并发再点、订单取消或超时），回 409 `conflict`；渠道已返回发票号的，仍另开短事务把 `provider_ref` 记到那条已作废的占位上（`repo.SetIntentProviderRef`，只在为空时写），以后这张发票被付了能按单号找回来源。前端收到 `conflict` 先刷新订单再判断能不能付。
    - 渠道失败或返回不合格时作废占位、回 503，再点支付会以 `订单号-序号` 重建。落库用 `context.WithoutCancel` 加 3 秒超时，用户断开也不留半状态。
  - 进程在两段之间退出留下的占位意图，30 秒后再点支付时被作废重建；巡检照常会查它。
  - 产品代码里只有 `CompleteIntent` 调 `CreatePayment`；测试用的一步建单 `CreateIntent` 只在 `helpers_pg_test.go` 里。
- 商户单号（`outTradeNo`）：
  - 订单首次支付使用订单号；后续重新发起支付使用 `订单号-序号`（`CountIntents` + 1，上限 64 字符）。
  - 回调与查单优先按 `out_trade_no` 查找对应的在途支付意图（`IntentRequiresAction`），意图记录对应渠道与方式快照。
- 回调与查单入账主链：
  - 回调 `HandleWebhook` 与查单 `Query` 均统一收拢至 `recordPayment` / `recordPaymentTx`。
  - 发票绑定：意图有 `provider_ref`（BTCPay、CoinPayments 建单时存的发票号）时，这次的渠道单号必须等于它（同店别的发票、孤儿发票、几套系统共用账户撞单号）；易支付不存 provider_ref，不受影响。
    - 不一致：记 Error 日志，`recordPayment` 在入账事务回滚后另开事务落一条证据事件（`payment_events`，`provider_event_id` = `ref_mismatch:` + 原事件号（截到 180 字节）、`processing_status = ignored`、`raw_payload` 只放 `reject` / `event_id` / `out_trade_no` / `channel_ref`），再回 `ErrProviderRefMismatch` 整笔拒收。原事件行随入账事务回滚、不占去重键，渠道重投时每次都重新核对；证据按原事件号去重（`InsertEvent` 撞键不插），同一事件只留一条。这两点由 `record_ref_pg_test.go` 的真提交用例（`newCommitEnv`）钉住，改这里别换回 `newEnv`。
    - **临时口径（待沙箱核实）**：CoinPayments 官方文档没写明建单响应 `invoices[].id` 与回调 `invoice.id`（及按 id 查发票的 `id`）是同一个号，在沙箱核实前 CoinPayments 不一致只记 Error 日志、照常入账、不落证据；核实一致后改回与 BTCPay 同样拒收，删掉 `record.go` 里这条分支。收回登记在 release skill 的发版前检查单里（带核对 SQL）。
  - 防重与幂等：按 `(ProviderID, PaymentRef)` 加咨询锁（`LockPaymentKey`），已入账记录比对金额，一致标记 `AlreadyHandled`，不一致回 409。
  - 结算保存点：调用 `Settler.SettlePayment` 前开启保存点 `payment_settle`。结算报错回滚至保存点（库里的写入与保存点之后登记的提交后函数一起撤掉，见 panel-architecture.md「事务」）；若返回 `NotPayableError` 则转入挂账（`CaseReleasedOrder`, `CaseExcessCapture`, `CaseIneligibleSubscription`, `CaseArchivedPlan`），并在同一事务落 `late_payment_cases` 与 `late_payment_suspense` 账目（`quarantine`）。
  - 订单结清后自动作废该订单名下其他在途意图（`CloseOrderIntents`）。
- 安全与查单约定：
  - 渠道凭据经 AAD 加密封存（`sealer.Seal` / `Open`），数据库不存明文密钥。后台渠道列表（`GET /v1/payment-providers`）把解封后的商户号、密钥、Webhook 密钥明文回显给管理员（2026-11-05 用户定，照 Xboard；无二次认证与审计护栏，解不开时留空不让列表失败）；日志与审计快照里仍不放明文。
  - 外部 HTTP 客户端统一用 `safehttp.Client(allowPrivate)`（包级两个共用客户端，适配器重建时复用连接）：不走环境代理、不跟随跳转、在拨号层执行 `safehttp.CheckDialAddr`，按解析后的真实 IP 拦截内网、环回与元数据地址（防 SSRF 与 DNS 重绑定），响应用 `safehttp.ReadBody` 限 256 KiB；单请求超时 `safehttp.Timeout` 6 秒（易支付与巡检查单也受它约束）；生产环境严禁开启 `AllowPrivateHost`。
  - 主动查单（`Query`）禁止在外部事务内或持有订单锁时调用，避免与回调入账加锁顺序交叉死锁。后台查单必须落审计记录。
- 给 order 的读接口（`service/history.go`）：`OrderHistory` 是一张单的支付尝试与收款（意图带用户选的 `Method`，收款的 `Method` 渠道没回时取意图的）；`OrderSummaries` 一批订单一条 SQL（`repo.OrderSummaries`），给 HasIntent、渠道（有收款取最近一笔收款的，否则最近一次意图的）与 `Method`（只取最近一笔收款的方式，线下收款是 `offline`，没有收款为 nil）。后台订单列表的「渠道」列靠它，不许改成逐单查。
- 数据巡检（report:integrity，见 `module-report-audit.md`「数据巡检」）：`service/integrity.go` 的 `SettledPaymentsSince` 给 `paid_at` 不早于窗口起点、没进挂账（`late_payment_cases.payment_id` 反连接）的收款与订单，report 再经 order 的 `UnsettledAmong` 核状态，算「收款了订单却没付」。前提是收款行与 Settler 结算同事务、订单不收就同事务开挂账案；改这条路径时同步该检查与运维手册第 16 章。
