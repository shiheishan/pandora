---
globs:
  - "panel/internal/module/promo/**"
---

# 优惠券模块

- 优惠券（promo）：
  - 流量重置单不收券（用户 10-14 定）：rejection `ErrCouponNotForReset`「流量重置不能使用优惠码」由 order 对重置单直接回，promo 的 `apply` 不认订单种类。
  - 没有用户端券试算接口（用户端金额全走 `v1/me/checkout/quote`）；promo 的 `CatalogReader` 只剩 `MissingPlans`。
  - 删券（`service/delete.go`，`DELETE /coupons/:id`、预检 `GET /coupons/:id/delete-preview`）：在保存点里试删，没被订单或核销记录引用的物理删除（`coupon_plans` 级联）；外键拦下的软删：`deleted_at` / `deleted_by` 并停用，订单与核销明细照常显示原代码，软删的券仍占着券码。预检用同一条 DELETE 试删再撤回，返回删除方式、核销记录数与其中仍有效的数。列表 `deleted=1` 只列已删除的，带删除时间与删除人邮箱。已删除的券不能再改、不能再删（`ErrCouponDeleted`）。
  - 用户端展示券（`service/offers.go`，迁移 00264）：券上四个布尔列 `show_new` / `show_lapsed` / `show_monthly` / `show_other` 是展示对象，只经 `POST /coupons/:id/display {audience}` 改（新建、批量生成不带；没变不写不审计，审计 `coupon.display_change`）。`GET v1/me/coupon-offers` 只发当前登录用户此刻用得了的展示券（启用、没删、在有效期内、总次数与每人次数没用完、用户组相符），快到期的在前，最多 `OffersMax` 张，只带券码与券面规则。展示不改使用规则：金额仍只走报价，用不用得上仍由 `apply` 判。
    - 对象按每张券自己的门槛分别判（`audienceOf`）：没付过钱 = 新客（手里有试用、赠送的套餐也算）；付过钱、没有生效套餐 = 已过期；生效套餐都按 1 个月一期付、每份的价都低于这张券的门槛（没有门槛不看价）= 月付在用；其余 = 其他在用。同一个人对两张券可以是不同的类。
    - 购买情况经 `BuyerReader` 注入（app 的 `promoBuyers`：order 的 `HasPaidOrder` 加 subscription 的 `LivePrices`，不含分销订阅）。发布开关 `release.marketing.coupon_offers` 按账号读（`OfferGate`，app 的 `promoOfferGate`）：关着回空列表、不读购买情况；没有展示中的券时同样不读。
