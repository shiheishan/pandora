-- +goose Up
-- 分销商折扣额度第二步：每月阶梯的本月累计。属 order 模块（docs/architecture.md 4.1）。
--
-- 订单本身只记打完折的价，不记原价；阶梯按本月原价累计判，所以每张分销单、分站单建单时同一事务记一行原价 list_amount，
-- 以及其中按阶梯折扣算的那部分 tier_amount 与当时的阶梯折扣 tier_bp（对账用的快照）。
-- 只在发布开关 release.reseller.discount_quota 对这位分销商开着时写；关着时不写（本月累计从开关打开时算起）。
-- 本月累计 = 本月（站点时区）建的、还待付 / 已付 / 已开通的单的 list_amount − returned_amount 合计：
--   分站单付款超时关掉自动不算；销毁分销订阅时按实退比例写 returned_amount（同 00266 的归还口径）。
-- created_at 是订单的建单时刻（复制自 orders.created_at，按月合计走索引，不连表扫全量）。
-- 只有 order 的 repo 读写；reseller 经 order 的 service 读本月累计。
-- 锁与耗时（整个迁移一个事务）：只建新表（外键指向 orders 与 users，建表时对它们拿 SHARE ROW EXCLUSIVE，空表上建外键不扫描），毫秒级。
--   预检：无。
--   失败回滚：任一步失败整笔回滚，库保持原样，重跑即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';

CREATE TABLE order_reseller_list_amounts (
  order_id        uuid          PRIMARY KEY REFERENCES orders (id) ON DELETE RESTRICT,
  user_id         uuid          NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  -- 这张单的原价（元，分销商的拿货原价，不是分站售价）
  list_amount     numeric(20,2) NOT NULL CHECK (list_amount > 0),
  -- 其中按阶梯折扣算的原价（元）；没用到阶梯为 0
  tier_amount     numeric(20,2) NOT NULL DEFAULT 0 CHECK (tier_amount >= 0 AND tier_amount <= list_amount),
  -- 下单时的阶梯折扣（万分比，快照）；没用到阶梯为空
  tier_bp         integer       CHECK (tier_bp > 0 AND tier_bp <= 9000),
  -- 销毁时从本月累计里扣回的原价（元）
  returned_amount numeric(20,2) NOT NULL DEFAULT 0 CHECK (returned_amount >= 0 AND returned_amount <= list_amount),
  created_at      timestamptz   NOT NULL,
  CONSTRAINT order_reseller_list_amounts_tier_shape CHECK ((tier_amount > 0) = (tier_bp IS NOT NULL))
);
-- 按月合计一位分销商的累计
CREATE INDEX order_reseller_list_amounts_user_idx ON order_reseller_list_amounts (user_id, created_at);

-- 累计是对账凭据：不许删（销毁时只改 returned_amount）
CREATE TRIGGER order_reseller_list_amounts_no_delete
  BEFORE DELETE ON order_reseller_list_amounts
  FOR EACH STATEMENT EXECUTE FUNCTION deny_delete();

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS (SELECT FROM order_reseller_list_amounts WHERE tier_amount > 0) THEN
    RAISE EXCEPTION '已有按每月阶梯定价的订单，不能回退（阶梯快照是对账凭据）';
  END IF;
END $$;
-- +goose StatementEnd
DROP TABLE order_reseller_list_amounts;
