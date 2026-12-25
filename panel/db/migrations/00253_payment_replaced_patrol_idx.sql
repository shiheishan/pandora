-- +goose Up
-- 给「被替换的旧支付意图」的有限巡检建部分索引（xiaobai 2026-12-25 定：换线路后旧线路收了钱、回调又丢了，要能查回来补进挂账）。属 payment 模块。
--
-- 巡检（payment 的 ClaimDueIntent，每分钟一轮）除了在途意图，还认领 24 小时内被换掉的旧意图
-- （status = cancelled、建过收银台、同单有更新的意图）。原有的 payment_intents_patrol_idx 只覆盖 requires_action，
-- 不建这条索引每次认领都要扫全部已取消的意图。
-- 锁与耗时（整个迁移在一个事务里，锁持到提交）：CREATE INDEX 拿 payment_intents 的 SHARE 锁，期间挡住写意图（发起支付、回调改状态），
--   读不受影响。表按订单数计，现在是几万行以内，建索引在秒级以内。
--   预检：SELECT count(*) FROM payment_intents; 到百万行量级时改用 concurrent-index.sql 样板（NO TRANSACTION + CONCURRENTLY）。
--   失败回滚：任一步失败（含 lock_timeout 超时）整笔回滚，库保持原样，换低峰重试；旧程序不用这条索引，没建上只是巡检慢。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';

-- payment 的 ClaimDueIntent 认领被替换的旧意图走它：status = 'cancelled' AND redirect_url <> '' AND created_at > now() - 24h
CREATE INDEX payment_intents_replaced_patrol_idx ON payment_intents (created_at)
  WHERE status = 'cancelled' AND redirect_url <> '';

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';

DROP INDEX payment_intents_replaced_patrol_idx;
