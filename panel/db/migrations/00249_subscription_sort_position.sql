-- +goose Up
-- 用户给「我的套餐」里自己的几份排顺序（xiaobai 2026-12-24 要的）。属 subscription 模块。
--
-- sort_position：1 起，小的在前；空 = 没排过。没排过的排在排过的后面，彼此仍按创建时间倒序，
-- 所以从没排过的账号看到的顺序与以前一样，排过之后新买的一份出现在最后，不顶掉他排在最前的那份。
-- 只影响用户端列表的先后，不参与计费、下发与任何判断；同一账号里允许重号（并发写时后写的整份覆盖，不需要唯一约束）。
-- 锁与耗时：加可空列只改目录、不重写表；同一语句里的 CHECK 按空值把已有行扫一遍，耗时与 subscriptions 行数成正比
--   （万行级，百毫秒内），期间持 ACCESS EXCLUSIVE，lock_timeout 5 秒拿不到就失败，不排队堵住拉取与续费。
-- 预检：SELECT count(*) FROM subscriptions。
-- 失败回滚：整个迁移一个事务，失败即全部回滚，重跑即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';

ALTER TABLE subscriptions
  ADD COLUMN sort_position integer CONSTRAINT subscriptions_sort_position_check CHECK (sort_position > 0);

-- +goose Down
-- 用户排好的顺序随列丢弃，列表回到按创建时间倒序。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';

ALTER TABLE subscriptions DROP COLUMN sort_position;
