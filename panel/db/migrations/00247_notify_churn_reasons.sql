-- +goose Up
-- notify：过期召回邮件里的「没续原因」（xiaobai 12-24 同意的十倍路径方案「续费那一下」第 3 项）。属 notify 模块。两件事：
--   1. 建 notify_churn_reasons：过期第 7 天那封召回里点的没续原因（连不上 / 暂时用不着 / 换了别家），一份订阅的一期只记一次
--      （主键 (subscription_id, period_end)），先点的为准。不登录就能记：链接带这一份这一期的签名令牌（notify 的 churn.go）。
--      营收日报按 reason、created_at 取数。
--   2. 加模板种子 subscription.recall_survey（3 渠道）：过期第 7 天那一档召回改发这一套，邮件与 Telegram 带三个原因链接。
--      正文与 registry_churn.go 逐字一致（TestSeedTemplatesMatchRegistry 对照）。
-- 锁与耗时：新表；notification_templates 几十行，瞬间完成。
-- 预检：无（表与模板码都是新的）。
-- 失败回滚：整笔回滚，库停在上一个迁移，重试即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

-- 不存用户 id、subscription_id 不挂外键：只是匿名的计数来源。彻底删除用户（purge_user_data，replica 模式不跑级联、
-- 删完逐条核对指向 subscriptions 的外键）不用为它改，删掉的订阅留下的原因照样计数。
CREATE TABLE notify_churn_reasons (
  subscription_id uuid        NOT NULL,
  period_end      timestamptz NOT NULL,
  reason          text        NOT NULL CHECK (reason IN ('cant_connect', 'not_needed', 'switched')),
  created_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (subscription_id, period_end)
);
-- 后台与日报按时间段数各原因的次数
CREATE INDEX notify_churn_reasons_created_idx ON notify_churn_reasons (created_at);

INSERT INTO notification_templates (code, channel, subject, body) VALUES
('subscription.recall_survey', 'email', '【{{site}}】你的套餐已过期 {{days}} 天',
'你好，

你的「{{plan}}」已于 {{expired_at}} 到期，至今已 {{days}} 天。

现在续费 {{renew_price}}，原订阅链接自动恢复，不用重新导入。点这里直接续费（没登录会先让你登录）：
{{renew_url}}

{{renew_deadline}} 后不能再原地续费，只能重新购买，并需要更换订阅链接。

没续的话，能告诉我们为什么吗？点一下就记下，不用登录：
连不上：{{reason_cant_connect_url}}
暂时用不着：{{reason_not_needed_url}}
换了别家：{{reason_switched_url}}

{{site}}'),
('subscription.recall_survey', 'inapp', '套餐已过期 {{days}} 天',
'你的「{{plan}}」已于 {{expired_at}} 到期。现在续费 {{renew_price}}，原订阅链接自动恢复，不用重新导入。点这条消息直接去续费；{{renew_deadline}} 后只能重新购买。'),
('subscription.recall_survey', 'telegram', '🔔 套餐已过期 {{days}} 天',
'你的「{{plan}}」已于 {{expired_at}} 到期。现在续费 {{renew_price}}，原链接自动恢复：
{{renew_url}}
{{renew_deadline}} 后只能重新购买。

没续的话，点一下告诉我们为什么：
连不上：{{reason_cant_connect_url}}
暂时用不着：{{reason_not_needed_url}}
换了别家：{{reason_switched_url}}');

-- +goose Down
-- 删 recall_survey 的投递记录与模板（去重键、已写的站内信留着无害）与原因表（记下的原因一起丢掉）。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

DELETE FROM notification_deliveries WHERE template_code = 'subscription.recall_survey';
DELETE FROM notification_templates WHERE code = 'subscription.recall_survey';
DROP TABLE notify_churn_reasons;
