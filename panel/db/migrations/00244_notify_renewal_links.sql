-- +goose Up
-- notify：到期类提醒带上续费入口（xiaobai 12-24 同意的十倍路径方案「续费那一下」第 1 项）的扩展一步。属 notify 模块。两件事：
--   1. 站内信加 target 列：点开后去的用户端页面（hash 路径，如 /checkout?renew=<订阅>）；空 = 照旧按模板码跳。
--   2. 加模板种子 subscription.ending、subscription.ended（各 3 渠道）：不能续费的订阅（一次性套餐、停止续费、已删除）
--      到期前与到期当时改发这两套，指去选购，不再写「记得及时续费」。正文与 registry_renewal.go 逐字一致（TestSeedTemplatesMatchRegistry 对照）。
--   三套到期类模板的默认正文这一版不动（只在程序里放宽变量白名单）：上一版程序不认新变量，正文先换了，只换程序回滚时
--   到期提醒会渲染失败。等这一版成了回滚基准，下一个迁移再换正文（扩展再收缩，panel-migrations.md）。
-- 锁与耗时：加可空列不带缺省值只改元数据，不重写表；ADD COLUMN 拿的 ACCESS EXCLUSIVE 锁持到事务结束，挡住站内信读写。
--   VALIDATE 扫一遍 notification_inbox（新列全空，与行数成正比；站内信按保留期清理，生产量级秒级以内）。
--   notification_templates 几十行，瞬间完成。
-- 预检：SELECT count(*), pg_size_pretty(pg_total_relation_size('notification_inbox')) FROM notification_inbox; 百万行以内秒级。
-- 失败回滚：整笔回滚，库停在上一个迁移，重试即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

ALTER TABLE notification_inbox ADD COLUMN target text;
ALTER TABLE notification_inbox ADD CONSTRAINT notification_inbox_target_check
  CHECK (target IS NULL OR (char_length(target) BETWEEN 2 AND 300 AND left(target, 1) = '/' AND left(target, 2) <> '//')) NOT VALID;
ALTER TABLE notification_inbox VALIDATE CONSTRAINT notification_inbox_target_check;

INSERT INTO notification_templates (code, channel, subject, body) VALUES
('subscription.ended', 'email', '【{{site}}】你的套餐已到期',
'你好，

你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。
这个套餐不能续费。想接着用，可以换一个套餐：
{{plans_url}}

{{site}}'),
('subscription.ended', 'inapp', '套餐已到期',
'你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。这个套餐不能续费，想接着用可以换一个套餐，点这条消息去选购。'),
('subscription.ended', 'telegram', '⌛ 套餐已到期',
'你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。这个套餐不能续费，想接着用可以换一个套餐：
{{plans_url}}'),
('subscription.ending', 'email', '【{{site}}】你的套餐 {{days}} 天后到期',
'你好，

你的「{{plan}}」将在 {{days}} 天后到期（{{expires_at}}），到期后节点会停止服务。
这个套餐不能续费。想接着用，可以换一个套餐：
{{plans_url}}

{{site}}'),
('subscription.ending', 'inapp', '套餐即将到期',
'你的「{{plan}}」将在 {{days}} 天后（{{expires_at}}）到期，到期后节点会停止服务。这个套餐不能续费，想接着用可以换一个套餐，点这条消息去选购。'),
('subscription.ending', 'telegram', '⏰ 套餐即将到期',
'你的「{{plan}}」将在 {{days}} 天后（{{expires_at}}）到期。这个套餐不能续费，想接着用可以换一个套餐：
{{plans_url}}');

-- +goose Down
-- 删两套新模板的投递记录与模板（去重键、已写的站内信留着无害）；删站内信的 target 列（点开改回按模板码跳）。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

DELETE FROM notification_deliveries WHERE template_code IN ('subscription.ending', 'subscription.ended');
DELETE FROM notification_templates WHERE code IN ('subscription.ending', 'subscription.ended');

ALTER TABLE notification_inbox DROP COLUMN target;
