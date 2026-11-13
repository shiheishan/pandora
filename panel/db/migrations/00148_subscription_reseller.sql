-- +goose Up
-- 分销订阅（2026-11-13 批 9，用户定「客户第一次用链接才开始算，只有经销商的才会用」）：
--   reseller：这份是分销商开出来卖的。不进「我的套餐」、不发到期通知、链接只用分销域名、App 配置名用分销商品牌名。
--   activation_pending：还没被客户端拉过。周期窗口先按开通时刻占位，第一次拉取时整体平移到「从现在起」；
--     待激活期间不进节点名单、不参与到期扫描与配额滚动。只有分销订阅、且只在生效中才能待激活。
--   事件类型加 first_use（第一次拉取激活，payload 记平移了多少秒）。
--
-- 锁与耗时：两列都是带常量默认值的 NOT NULL 列，PG 11+ 只改目录不重写表；CHECK 要扫一遍订阅表（万行量级，毫秒级）；
--   部分索引在空集合上建，瞬间完成。subscription_events 的 CHECK 用 NOT VALID 换（同 00040），不扫历史行。
-- 预检：无需。
-- 失败回滚：任一步失败整笔回滚，库保持原样，重跑即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '5min';

ALTER TABLE subscriptions ADD COLUMN reseller boolean NOT NULL DEFAULT false;
ALTER TABLE subscriptions ADD COLUMN activation_pending boolean NOT NULL DEFAULT false;
ALTER TABLE subscriptions ADD CONSTRAINT subscriptions_pending_shape
  CHECK (NOT activation_pending OR (reseller AND status = 'active'));
CREATE INDEX subscriptions_reseller_user_idx ON subscriptions (user_id, created_at DESC) WHERE reseller;

ALTER TABLE subscription_events DROP CONSTRAINT subscription_events_event_type_check;
ALTER TABLE subscription_events ADD CONSTRAINT subscription_events_event_type_check
  CHECK (event_type IN ('activated', 'renewed', 'extended', 'plan_changed', 'expired', 'renewal_closed', 'link_rotated',
                        'first_use')) NOT VALID;

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '5min';
-- 不可逆的部分：已写的 first_use 事件行留着，所以旧 CHECK 以 NOT VALID 加回（同 00100 的做法）。
-- 回滚后分销订阅变成普通订阅：待激活的那些按占位窗口照常计时、出现在分销商的「我的套餐」里，回滚代码前先销毁或激活它们。
ALTER TABLE subscription_events DROP CONSTRAINT subscription_events_event_type_check;
ALTER TABLE subscription_events ADD CONSTRAINT subscription_events_event_type_check
  CHECK (event_type IN ('activated', 'renewed', 'extended', 'plan_changed', 'expired', 'renewal_closed', 'link_rotated')) NOT VALID;
DROP INDEX subscriptions_reseller_user_idx;
ALTER TABLE subscriptions DROP CONSTRAINT subscriptions_pending_shape;
ALTER TABLE subscriptions DROP COLUMN activation_pending;
ALTER TABLE subscriptions DROP COLUMN reseller;
