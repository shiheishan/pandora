-- +goose Up
-- 节点在线升级分波次滚动编排与失败自动熔断：
--   batch_id 标识同一次批量滚动发起（单台/两台即时下发或单机退回可为 NULL），wave_index 为波次序号（0 为金丝雀首波，1..K 为后续滚动波）；
--   status 扩充 queued（排队待发，不参与超时巡检，放行转 sent 时才起算 deadline_at）与 cancelled（前序波次失败自动熔断或管理员手动停止）。
-- 回滚兼容（只换回上一版程序、不退迁移）：
--   1. 新列 batch_id 可空、wave_index 带常量缺省 0，旧程序 INSERT 不带这两列照常写入；
--   2. 原部分唯一索引 server_instance_upgrades_open_key（WHERE status IN ('sent', 'staged')）原样保留，
--      旧程序的 ON CONFLICT (instance_id) WHERE status IN ('sent', 'staged') 不会报 42P10；
--      新程序另建 server_instance_upgrades_active_key 覆盖 ('queued', 'sent', 'staged') 防止排队中的机器被重复建单。
--      注意：只换回旧版程序（不退迁移）前，若存在排队中的分波升级，须先在后台点「停止后续波次」（调 CancelQueuedUpgrades）把 queued 行转为 cancelled；
--      否则 PG 虽会把 active_key 一并推作旧程序 ON CONFLICT (instance_id) WHERE status IN ('sent', 'staged') DO NOTHING 的仲裁索引（不报 23505，走 DO NOTHING 插 0 行），
--      但旧程序既不会推进存量 queued 行、又因插 0 行而发不出新升级，机器会一直被挂起的 queued 行挡住；
--   3. deadline_at 保持 NOT NULL 与 deadline_at > created_at，旧程序扫描非指针 time.Time 不遇 NULL。
-- 锁与耗时：server_instance_upgrades 是每次发版每台一条的轻量运维表（通常几百至几千行），加列、换 CHECK 与建部分索引均为毫秒级。
--   预检：SELECT count(*) FROM server_instance_upgrades;
--   失败回滚：整个迁移在单事务内执行，任一步超时或失败整笔回滚，库保持在 00229。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '5min';

ALTER TABLE server_instance_upgrades
  ADD COLUMN batch_id uuid,
  ADD COLUMN wave_index smallint NOT NULL DEFAULT 0 CHECK (wave_index >= 0);

ALTER TABLE server_instance_upgrades
  DROP CONSTRAINT server_instance_upgrades_status_check,
  DROP CONSTRAINT server_instance_upgrades_finished_shape,
  DROP CONSTRAINT server_instance_upgrades_reason_shape;

ALTER TABLE server_instance_upgrades
  ADD CONSTRAINT server_instance_upgrades_status_check CHECK (
    status IN ('queued', 'sent', 'staged', 'succeeded', 'failed', 'rolled_back', 'timed_out', 'cancelled')),
  ADD CONSTRAINT server_instance_upgrades_finished_shape CHECK (
    (status IN ('succeeded', 'failed', 'rolled_back', 'timed_out', 'cancelled')) = (finished_at IS NOT NULL)),
  ADD CONSTRAINT server_instance_upgrades_reason_shape CHECK (
    status NOT IN ('failed', 'rolled_back', 'cancelled') OR reason_code IS NOT NULL);

CREATE UNIQUE INDEX server_instance_upgrades_active_key
  ON server_instance_upgrades (instance_id)
  WHERE status IN ('queued', 'sent', 'staged');

CREATE INDEX server_instance_upgrades_batch_wave
  ON server_instance_upgrades (batch_id, wave_index)
  WHERE batch_id IS NOT NULL;

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '5min';

DROP INDEX IF EXISTS server_instance_upgrades_batch_wave;
DROP INDEX IF EXISTS server_instance_upgrades_active_key;

DELETE FROM server_instance_upgrades WHERE status IN ('queued', 'cancelled');

ALTER TABLE server_instance_upgrades
  DROP CONSTRAINT server_instance_upgrades_reason_shape,
  DROP CONSTRAINT server_instance_upgrades_finished_shape,
  DROP CONSTRAINT server_instance_upgrades_status_check;

ALTER TABLE server_instance_upgrades
  ADD CONSTRAINT server_instance_upgrades_status_check CHECK (
    status IN ('sent', 'staged', 'succeeded', 'failed', 'rolled_back', 'timed_out')),
  ADD CONSTRAINT server_instance_upgrades_finished_shape CHECK (
    (status IN ('succeeded', 'failed', 'rolled_back', 'timed_out')) = (finished_at IS NOT NULL)),
  ADD CONSTRAINT server_instance_upgrades_reason_shape CHECK (
    status NOT IN ('failed', 'rolled_back') OR reason_code IS NOT NULL);

ALTER TABLE server_instance_upgrades
  DROP COLUMN wave_index,
  DROP COLUMN batch_id;
