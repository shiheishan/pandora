-- +goose Up
-- subscription 模块：给「分销销毁」吊销的凭据按订阅加部分索引（12-19 每小时报错分组 slow sql 复发）。
--
-- 分销中心统计（order 的 ResellerDaily，GET /v1/me/reseller/stats）数销毁份数时按 subscription_id 连
-- subscription_credentials，而这张表按订阅只有「有效凭据」的部分唯一索引 subscription_credentials_one_active。
-- pgx 每条连接把语句预备好，同一连接第 6 次起 PostgreSQL 改用通用计划：它估经销商只有一两份订阅，
-- 选了「每份分销订阅都整张扫一遍凭据表」的嵌套循环。生产上一个经销商 1075 份分销订阅、凭据 5 千行时
-- 单条 0.5–1.2 秒（同一接口用定制计划只要 10–30 毫秒）；有了这个索引，内层换成按订阅的索引查找。
-- 锁与耗时：普通 CREATE INDEX 持 SHARE 锁，挡这张表的写（读不挡）；生产 5 千行，毫秒级。
--   预检：SELECT count(*) FROM subscription_credentials；到百万行级再改成 NO TRANSACTION 迁移用 CONCURRENTLY。
--   失败回滚：任一步失败（含 lock_timeout 超时）整笔回滚，库保持原样，重试即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';

CREATE INDEX subscription_credentials_reseller_destroyed_idx ON subscription_credentials (subscription_id, revoked_at)
  WHERE revoked_reason = 'reseller_destroyed';

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';

DROP INDEX IF EXISTS subscription_credentials_reseller_destroyed_idx;
