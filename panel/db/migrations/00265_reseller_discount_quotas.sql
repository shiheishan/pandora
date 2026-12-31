-- +goose Up
-- 分销商折扣额度第一步（xiaobai 12-30 要给进货最多的分销商做阶梯折扣）。属 reseller 模块（docs/architecture.md 4.1）。
--
-- 管理员给某个分销商发一笔额度：按原价金额算（不按单数，单价差十倍），写明折扣与到期时刻。分销商开、续、礼品卡兑换、
-- 分站拿货价都先吃额度里的折扣，用完或过期回到平时的折扣。用了多少记在 order 模块的 order_discount_quota_uses（00266），
-- 这张表只记发了什么、停没停；只有 reseller 的 repo 读写它。
-- 发布开关 release.reseller.discount_quota 种成关：关着时不读、不写这张表，定价与上一版逐分相同；
-- 只换程序回滚到不认识额度的旧程序时，旧程序按平时折扣算，不会多给优惠。
-- 锁与耗时（整个迁移一个事务）：只建新表、插一行开关，不碰已有表的数据，毫秒级。
--   预检：无。
--   失败回滚：任一步失败整笔回滚，库保持原样，重跑即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';

CREATE TABLE reseller_discount_quotas (
  id          uuid          PRIMARY KEY DEFAULT uuidv7(),
  reseller_id uuid          NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  -- 额度里的折扣（万分比，与 resellers.discount_bp 同一口径，上限同 settings 的 ResellerDiscountBPMax）
  discount_bp integer       NOT NULL CHECK (discount_bp > 0 AND discount_bp <= 9000),
  -- 额度大小：能按这个折扣买的原价合计（元）
  amount      numeric(20,2) NOT NULL CHECK (amount > 0 AND amount <= 100000),
  expires_at  timestamptz   NOT NULL,
  note        text          NOT NULL DEFAULT '' CHECK (char_length(note) <= 200),
  created_by  uuid          NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  created_at  timestamptz   NOT NULL DEFAULT now(),
  -- 管理员提前停用：之后不再用，已用的不退
  revoked_at  timestamptz,
  revoked_by  uuid          REFERENCES users (id) ON DELETE RESTRICT,
  CONSTRAINT reseller_discount_quotas_window CHECK (expires_at > created_at),
  CONSTRAINT reseller_discount_quotas_revoked_shape CHECK ((revoked_at IS NULL) = (revoked_by IS NULL))
);
-- 分销商的额度列表与定价时取生效中的额度
CREATE INDEX reseller_discount_quotas_owner_idx ON reseller_discount_quotas (reseller_id, created_at DESC);

-- 额度是对账凭据：不许删，只能停用
CREATE TRIGGER reseller_discount_quotas_no_delete
  BEFORE DELETE ON reseller_discount_quotas
  FOR EACH STATEMENT EXECUTE FUNCTION deny_delete();

INSERT INTO feature_switches (code, enabled, reason) VALUES
  ('release.reseller.discount_quota', false, '额度定价验收后在后台打开；关着时按平时折扣算');

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS (SELECT FROM reseller_discount_quotas) THEN
    RAISE EXCEPTION '已经发过折扣额度，不能回退（额度与用量是对账凭据）';
  END IF;
END $$;
-- +goose StatementEnd
DELETE FROM feature_switches WHERE code = 'release.reseller.discount_quota';
DROP TABLE reseller_discount_quotas;
