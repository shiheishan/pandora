-- +goose Up
-- 告警中心加来源 system：系统状态里判为不可用的组件（serve 每 5 分钟评估一次）进告警中心。
-- 锁与耗时：DROP/ADD CONSTRAINT 拿 admin_alerts 的 ACCESS EXCLUSIVE，ADD 要扫一遍全表核对；表按 180 天保留、只有告警行，毫秒级。
-- 预检：无（新 CHECK 是旧集合的超集，现有行都满足）。
-- 失败回滚：整个迁移一个事务，拿不到锁 5 秒后失败、库不变，重跑即可。
SET LOCAL lock_timeout = '5s';
ALTER TABLE admin_alerts DROP CONSTRAINT admin_alerts_source_check;
ALTER TABLE admin_alerts ADD CONSTRAINT admin_alerts_source_check
  CHECK (source IN ('node_defense', 'sub_defense', 'access', 'integrity', 'system'));

-- +goose Down
SET LOCAL lock_timeout = '5s';
-- 回退前先删 system 来源的告警（旧 CHECK 容不下它们）；告警是派生提醒，删掉不丢业务数据。
DELETE FROM admin_alerts WHERE source = 'system';
ALTER TABLE admin_alerts DROP CONSTRAINT admin_alerts_source_check;
ALTER TABLE admin_alerts ADD CONSTRAINT admin_alerts_source_check
  CHECK (source IN ('node_defense', 'sub_defense', 'access', 'integrity'));
