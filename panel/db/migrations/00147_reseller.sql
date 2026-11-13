-- +goose Up
-- 分销（2026-11-13 批 9，用户定「用户自己有一个专门批量转卖的后台……申请要人工审核」）：
--   reseller_applications：申请历史，只追加加状态更新；每人同时至多一条待审（部分唯一索引）。审核通过才建 resellers 行。
--   resellers：分销商。brand_name 是分销商自己设的品牌名，用作他卖出的订阅在 App 里的配置名（不露站点名）。
--   属主 reseller 模块；订阅、订单、余额仍归各自模块，这里只记谁是分销商。
--
-- 锁与耗时：新建两张空表，只加对 users 的外键，瞬间完成。
-- 预检：无需。
-- 失败回滚：整个迁移一个事务，失败即全部回滚，重跑即可。
SET LOCAL lock_timeout = '5s';

CREATE TABLE reseller_applications (
  id              uuid        PRIMARY KEY DEFAULT uuidv7(),
  user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  contact         text        NOT NULL CHECK (char_length(btrim(contact)) BETWEEN 1 AND 100),
  channel         text        NOT NULL CHECK (char_length(channel) <= 500),
  expected_volume text        NOT NULL CHECK (char_length(expected_volume) <= 100),
  status          text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
  reviewed_by     uuid        REFERENCES users (id) ON DELETE RESTRICT,
  reviewed_at     timestamptz,
  reject_reason   text        CHECK (reject_reason IS NULL OR char_length(reject_reason) <= 200),
  created_at      timestamptz NOT NULL DEFAULT now(),
  -- 待审时没有审核信息；审过的一定有审核时刻；只有驳回才带原因
  CONSTRAINT reseller_applications_review_shape CHECK (
    (status = 'pending') = (reviewed_at IS NULL)
    AND (reject_reason IS NULL OR status = 'rejected'))
);
CREATE UNIQUE INDEX reseller_applications_one_pending ON reseller_applications (user_id) WHERE status = 'pending';
CREATE INDEX reseller_applications_status_idx ON reseller_applications (status, created_at DESC);
CREATE INDEX reseller_applications_user_idx ON reseller_applications (user_id, created_at DESC);

CREATE TABLE resellers (
  user_id     uuid        PRIMARY KEY REFERENCES users (id) ON DELETE RESTRICT,
  status      text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
  brand_name  text        NOT NULL DEFAULT '' CHECK (char_length(brand_name) <= 40),
  note        text        NOT NULL DEFAULT '' CHECK (char_length(note) <= 200),
  approved_by uuid        REFERENCES users (id) ON DELETE RESTRICT,
  approved_at timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
SET LOCAL lock_timeout = '5s';
-- 回滚后没有分销商与申请记录；他们开过的订阅、订单、余额不受影响（不引用这两张表）
DROP TABLE resellers;
DROP TABLE reseller_applications;
