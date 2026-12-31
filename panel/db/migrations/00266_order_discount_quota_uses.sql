-- +goose Up
-- 分销商折扣额度第一步：每张分销单、分站单从哪笔额度用了多少原价。属 order 模块（docs/architecture.md 4.1）。
--
-- 建单时 order 按额度分配定价（order/service/discount_quota.go），同一事务写这里；一单跨过额度边界时，额度剩多少原价就有多少
-- 按额度折扣算，其余按平时折扣，整单只截一次分，所以一单可能有几行（几笔额度）。
-- 一笔额度已用 = 这里 list_amount − returned_amount 的合计，只算还待付、已付、已开通的单：分站单付款超时关掉就自动放回。
-- 销毁分销订阅时按实退比例写 returned_amount（全额退的全还，按用量折的按同一比例还，向零截到分）。
-- 只有 order 的 repo 读写；reseller 经 order 的 service 读用量。
-- 锁与耗时（整个迁移一个事务）：只建新表（外键指向 orders 与 reseller_discount_quotas，建表时对它们拿 SHARE ROW EXCLUSIVE，
--   空表上建外键不扫描），毫秒级。
--   预检：无。
--   失败回滚：任一步失败整笔回滚，库保持原样，重跑即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';

CREATE TABLE order_discount_quota_uses (
  order_id        uuid          NOT NULL REFERENCES orders (id) ON DELETE RESTRICT,
  quota_id        uuid          NOT NULL REFERENCES reseller_discount_quotas (id) ON DELETE RESTRICT,
  -- 下单时额度里的折扣（万分比，快照）
  discount_bp     integer       NOT NULL CHECK (discount_bp > 0 AND discount_bp <= 9000),
  -- 这一单有多少原价按额度折扣算（元）
  list_amount     numeric(20,2) NOT NULL CHECK (list_amount > 0),
  -- 销毁时还回额度的原价（元）
  returned_amount numeric(20,2) NOT NULL DEFAULT 0 CHECK (returned_amount >= 0 AND returned_amount <= list_amount),
  created_at      timestamptz   NOT NULL DEFAULT now(),
  PRIMARY KEY (order_id, quota_id)
);
-- 按额度合计用量
CREATE INDEX order_discount_quota_uses_quota_idx ON order_discount_quota_uses (quota_id);

-- 用量是对账凭据：不许删（销毁时只改 returned_amount）
CREATE TRIGGER order_discount_quota_uses_no_delete
  BEFORE DELETE ON order_discount_quota_uses
  FOR EACH STATEMENT EXECUTE FUNCTION deny_delete();

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS (SELECT FROM order_discount_quota_uses) THEN
    RAISE EXCEPTION '已有按折扣额度定价的订单，不能回退（用量是对账凭据）';
  END IF;
END $$;
-- +goose StatementEnd
DROP TABLE order_discount_quota_uses;
