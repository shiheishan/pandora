-- +goose Up
-- 分销商折扣额度第二步：每月阶梯（协调线程 12-31 定，xiaobai 把营销规则交给它）。属 reseller 模块（docs/architecture.md 4.1）。
--
-- 后台给某个分销商配一档：本月（站点时区自然月）原价累计到 tier_threshold 之前按平时折扣，超出的部分按 tier_discount_bp。
-- 两列同时为空 = 没配阶梯。按原价金额算、不按单数（单价差十倍）。本月累计记在 order 模块的 order_reseller_list_amounts（00267）。
-- 只在发布开关 release.reseller.discount_quota 对他开着时生效（与折扣额度同一个开关）；关着时不读这两列、不写 00267，定价与上一版逐分一致。
-- 锁与耗时（整个迁移一个事务）：resellers 加两个可空列（只改目录）和两条 CHECK（对现有行校验一次，分销商表只有几十行），
--   对 resellers 拿 ACCESS EXCLUSIVE，毫秒级；lock_timeout 5 秒拿不到锁就失败，重跑即可。
--   预检：无。
--   失败回滚：任一步失败整笔回滚，库保持原样，重跑即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';

ALTER TABLE resellers
  -- 本月原价累计到多少元之后按阶梯折扣
  ADD COLUMN tier_threshold   numeric(20,2),
  -- 阶梯折扣（万分比，与 discount_bp 同一口径，上限同 settings 的 ResellerDiscountBPMax）
  ADD COLUMN tier_discount_bp integer,
  ADD CONSTRAINT resellers_monthly_tier_shape CHECK ((tier_threshold IS NULL) = (tier_discount_bp IS NULL)),
  ADD CONSTRAINT resellers_monthly_tier_range CHECK (
    tier_threshold IS NULL OR (tier_threshold > 0 AND tier_threshold <= 1000000 AND tier_discount_bp > 0 AND tier_discount_bp <= 9000));

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';
-- 退回会丢掉配好的阶梯（只是配置；已按阶梯定价的单在 00267 里有快照）
ALTER TABLE resellers
  DROP CONSTRAINT resellers_monthly_tier_range,
  DROP CONSTRAINT resellers_monthly_tier_shape,
  DROP COLUMN tier_discount_bp,
  DROP COLUMN tier_threshold;
