---
globs:
  - "panel/internal/module/reseller/**/discount_quota*.go"
  - "panel/internal/module/order/**/discount_quota*.go"
  - "panel/internal/module/order/service/reseller*.go"
  - "panel/internal/module/order/service/storefront*.go"
  - "panel/internal/app/reseller_discount_quota_pg_test.go"
  - "panel/frontend/src/admin/screens/reseller/QuotaPanel.tsx"
---

# 分销商折扣额度（第一步，12-31）

- 是什么：后台给某个分销商发一笔「按某个折扣买多少原价」的额度，写明折扣（万分比 1–9000）、额度（原价合计 0.01–100000 元）、到期时刻（晚于现在、最远 366 天后）、备注（≤200 字）。分销商下单先吃额度，用完或到期回到平时折扣（`discountOf`）。额度按原价金额算、不按单数：单价能差十倍，按单数会让大单白占额度。
- 属主：额度表 `reseller_discount_quotas`（00265，reseller 模块，不许删，停用写 `revoked_at`/`revoked_by`）；用量表 `order_discount_quota_uses`（00266，order 模块，每张单从每笔额度用了多少原价 `list_amount`、销毁还回多少 `returned_amount`，不许删）。reseller 经 order 的 `DiscountQuotaUsages` 读用量，不碰 order 的表。
- 发布开关 `release.reseller.discount_quota`（00265 种成关，按账号先开）：关着时 reseller 不读额度表、交给 order 的额度为空（`activeQuotas`），定价走原来的 `resellerPrice`，不写用量表，与上一版逐分一致；读开关出错时定价返回错误（不当成关着），分销中心总览只是不显示额度。发额度要开关对这位分销商开着（否则 503）；停用开关关着也能做（只是收紧，登记为非高危）。
- 定价（`order/service/discount_quota.go` 的 `quotaPool.price`）：同时有几笔时先用到期早的；比平时折扣不优惠的那笔不用（分销中心也不显示）。**跨边界的那一单拆开算**：额度剩多少原价就有多少按额度折扣，其余按平时折扣，整单只截一次分（向零）。例：原价 10、额度 5 折剩 4、平时 7 折 → 4 × 0.5 + 6 × 0.7 = 6.20。一批多份时按顺序逐份吃，前面的份先用。
- 四处同一个池：开通 `OpenResellerBatch`、续费 `RenewResellerBatch` 与报价 `QuoteResellerRenewal`、礼品卡兑换（开卡时按平时价报，兑换那一刻按额度定价）、分站拿货价（能不能卖仍按平时折扣的拿货价判，记下的 `shop_cost` 用额度）。四处都在同一事务里先 `lockActive`（分销商行 FOR UPDATE）再读额度，发额度与停用也锁这一行，同一人的建单与发、停串行，不会超用。
- 用量 = `list_amount − returned_amount` 的合计，只算待付、已付、已开通的单：分站单付款超时关掉自动放回。销毁一份分销订阅（`returnQuotaUses`）只还本期那几单，还 `list_amount × min(退款, 实付) ÷ 实付`（向零截到分），全额退的全还；每行只还一次（`returned_amount = 0` 作更新条件）。归还不看开关：开过又关上以后，销毁用过额度的单照样写 `returned_amount`，用量表要对得上历史退款；从没开过的站点没有用量行，什么都不写。
- 接口：后台 `GET /v1/resellers/:id/discount-quotas`（`released` 加最多 50 笔，新的在前，带用量、单数、状态 active / used_up / expired / revoked）、`POST …/discount-quotas`（201 带 id，挂幂等 `reseller_quota_grant`，与插入同一事务录响应；前端一次发放意图一把键，到期时刻按第一次点的算，重试复用同一个请求体）、`POST …/discount-quotas/:qid/revoke`（204，已停用或已过期 409）；用户端 `GET /v1/me/reseller` 多 `discount_quotas`（生效中、有剩余、比平时更优惠的，按先用哪笔排；只有 id、几折、额度、剩余、到期五个字段，`myQuotaDTO`，后台备注不出去）。礼品卡兑换后卡上的 `unit_price` 与兑换审计记实扣（用了额度就比平时价少）。开、续的 `unit_price` 仍是平时单价，`total` 是实扣。审计 `reseller.discount_quota_granted` / `reseller.discount_quota_revoked`（资源 user）。
- 页面：后台分销商详情「折扣额度」（`QuotaPanel.tsx`，表单逻辑 `logic.ts` 的 `quotaGrantBody`）；分销中心总览一行「折扣额度 x 折 · 还剩 ¥… 原价 · 日期 到期」，开订阅的扣款预估用 `quotaBatchTotal`（与 Go 同一算法）。
- 用例：`app/reseller_discount_quota_pg_test.go`（开关关着逐分不变且不写表、开通跨边界、更差的不用、兑换、续费报价与实续一致、销毁归还、开关关着能停用、停过的再停 409、账本平衡）、`order/service/discount_quota_pg_test.go`（`TestQuotaPoolPrice` 拆分只截一次与先到期先用、`TestShopCostUsesQuota`、`TestDestroyReturnsQuotaByRefundRatio`）。并发不超用靠分销商行锁，没有专门的并发用例。
- 第二步（自动发额度的规则）还没做，等 xiaobai 选方案。
