-- +goose Up
-- notify：到期类提醒带上续费入口（xiaobai 12-24 同意的十倍路径方案「续费那一下」第 1 项）的收缩一步。属 notify 模块。
-- 到期前、到期当时、过期召回三套模板（各 3 渠道）的默认文案换成带续费页链接、续费价格与最后期限的（变量 renew_url、
-- renew_price、renew_deadline 由 00244 那一版放进白名单，那一版起的程序都认，只换程序回滚到它不会渲染失败）。
-- 只改主题与正文仍是旧默认文案的行；后台改过的不动（新变量照样能在后台加进去）。正文与 registry.go 逐字一致（TestSeedTemplatesMatchRegistry 对照）。
-- 锁与耗时：notification_templates 几十行，瞬间完成。
-- 预检：无（条件不命中就不改正文）。
-- 失败回滚：整笔回滚，库停在上一个迁移，重试即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

UPDATE notification_templates
   SET subject = '【{{site}}】你的套餐已到期',
       body = '你好，

你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。

续费 {{renew_price}} 即可恢复。订阅链接不变，在 App 里更新一次订阅就行，不用重新导入。点这里直接续费（没登录会先让你登录）：
{{renew_url}}

{{renew_deadline}} 前都能原地续费；过了这个时间旧链接作废，只能重新购买并更换订阅链接。

{{site}}'
 WHERE code = 'subscription.expired' AND channel = 'email'
   AND subject = '【{{site}}】你的套餐已到期'
   AND body = '你好，

你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。
续费后在客户端里更新一次订阅即可恢复，订阅链接不变，无需重新导入。
过期满 30 天后将不能再原地续费，只能重新购买并更换订阅链接。

{{site}}';

UPDATE notification_templates
   SET subject = '套餐已到期',
       body = '你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。续费 {{renew_price}} 即可恢复，链接不变，在 App 里更新一次订阅就行。点这条消息直接去续费；{{renew_deadline}} 后不能再原地续费。'
 WHERE code = 'subscription.expired' AND channel = 'inapp'
   AND subject = '套餐已到期'
   AND body = '你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。续费后在客户端里更新订阅即可恢复，订阅链接不变。';

UPDATE notification_templates
   SET subject = '⌛ 套餐已到期',
       body = '你的「{{plan}}」已于 {{expired_at}} 到期。续费 {{renew_price}} 即可恢复，链接不变：
{{renew_url}}
{{renew_deadline}} 后不能再原地续费。'
 WHERE code = 'subscription.expired' AND channel = 'telegram'
   AND subject = '⌛ 套餐已到期'
   AND body = '你的「{{plan}}」已于 {{expired_at}} 到期，续费后更新订阅即可恢复，链接不变。';

UPDATE notification_templates
   SET subject = '【{{site}}】你的套餐 {{days}} 天后到期',
       body = '你好，

你的「{{plan}}」将在 {{days}} 天后到期（{{expires_at}}），到期后节点会停止服务。

续费 {{renew_price}}，续费后链接不变，不用重新导入。点这里直接续费（没登录会先让你登录）：
{{renew_url}}

过期后到 {{renew_deadline}} 前还能原地续费；过了这个时间旧链接作废，只能重新购买。

{{site}}'
 WHERE code = 'subscription.expiring' AND channel = 'email'
   AND subject = '【{{site}}】你的套餐 {{days}} 天后到期'
   AND body = '你好，

你的「{{plan}}」将在 {{days}} 天后到期（{{expires_at}}）。
到期后节点将停止服务，请及时续费以免影响使用。

{{site}}';

UPDATE notification_templates
   SET subject = '套餐即将到期',
       body = '你的「{{plan}}」将在 {{days}} 天后（{{expires_at}}）到期，到期后节点会停止服务。续费 {{renew_price}}，链接不变，点这条消息直接去续费。过期后到 {{renew_deadline}} 前还能原地续费。'
 WHERE code = 'subscription.expiring' AND channel = 'inapp'
   AND subject = '套餐即将到期'
   AND body = '你的「{{plan}}」将在 {{days}} 天后（{{expires_at}}）到期。到期后节点会停止服务，记得及时续费。';

UPDATE notification_templates
   SET subject = '⏰ 套餐即将到期',
       body = '你的「{{plan}}」将在 {{days}} 天后（{{expires_at}}）到期。续费 {{renew_price}}，链接不变：
{{renew_url}}
过期后到 {{renew_deadline}} 前还能原地续费。'
 WHERE code = 'subscription.expiring' AND channel = 'telegram'
   AND subject = '⏰ 套餐即将到期'
   AND body = '你的「{{plan}}」将在 {{days}} 天后（{{expires_at}}）到期，记得续费。';

UPDATE notification_templates
   SET subject = '【{{site}}】你的套餐已过期 {{days}} 天',
       body = '你好，

你的「{{plan}}」已于 {{expired_at}} 到期，至今已 {{days}} 天。

现在续费 {{renew_price}}，原订阅链接自动恢复，不用重新导入。点这里直接续费（没登录会先让你登录）：
{{renew_url}}

{{renew_deadline}} 后不能再原地续费，只能重新购买，并需要更换订阅链接。

{{site}}'
 WHERE code = 'subscription.recall' AND channel = 'email'
   AND subject = '【{{site}}】你的套餐已过期 {{days}} 天'
   AND body = '你好，

你的「{{plan}}」已于 {{expired_at}} 到期，至今已 {{days}} 天。
现在续费，原订阅链接自动恢复，无需重新导入；过期满 30 天后只能重新购买，并需要更换订阅链接。

{{site}}';

UPDATE notification_templates
   SET subject = '套餐已过期 {{days}} 天',
       body = '你的「{{plan}}」已于 {{expired_at}} 到期。现在续费 {{renew_price}}，原订阅链接自动恢复，不用重新导入。点这条消息直接去续费；{{renew_deadline}} 后只能重新购买。'
 WHERE code = 'subscription.recall' AND channel = 'inapp'
   AND subject = '套餐已过期 {{days}} 天'
   AND body = '你的「{{plan}}」已于 {{expired_at}} 到期。现在续费，原订阅链接自动恢复，无需重新导入；过期满 30 天后只能重新购买。';

UPDATE notification_templates
   SET subject = '🔔 套餐已过期 {{days}} 天',
       body = '你的「{{plan}}」已于 {{expired_at}} 到期。现在续费 {{renew_price}}，原链接自动恢复：
{{renew_url}}
{{renew_deadline}} 后只能重新购买。'
 WHERE code = 'subscription.recall' AND channel = 'telegram'
   AND subject = '🔔 套餐已过期 {{days}} 天'
   AND body = '你的「{{plan}}」已于 {{expired_at}} 到期，现在续费原链接自动恢复。';

-- +goose Down
-- 三套到期类模板仍是本迁移写的默认文案时还原成旧的（后台改过的不动；手动改成与新默认逐字相同的也会被还原，分不出来）。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

UPDATE notification_templates
   SET subject = '【{{site}}】你的套餐已到期',
       body = '你好，

你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。
续费后在客户端里更新一次订阅即可恢复，订阅链接不变，无需重新导入。
过期满 30 天后将不能再原地续费，只能重新购买并更换订阅链接。

{{site}}'
 WHERE code = 'subscription.expired' AND channel = 'email'
   AND subject = '【{{site}}】你的套餐已到期'
   AND body = '你好，

你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。

续费 {{renew_price}} 即可恢复。订阅链接不变，在 App 里更新一次订阅就行，不用重新导入。点这里直接续费（没登录会先让你登录）：
{{renew_url}}

{{renew_deadline}} 前都能原地续费；过了这个时间旧链接作废，只能重新购买并更换订阅链接。

{{site}}';

UPDATE notification_templates
   SET subject = '套餐已到期',
       body = '你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。续费后在客户端里更新订阅即可恢复，订阅链接不变。'
 WHERE code = 'subscription.expired' AND channel = 'inapp'
   AND subject = '套餐已到期'
   AND body = '你的「{{plan}}」已于 {{expired_at}} 到期，节点已停止服务。续费 {{renew_price}} 即可恢复，链接不变，在 App 里更新一次订阅就行。点这条消息直接去续费；{{renew_deadline}} 后不能再原地续费。';

UPDATE notification_templates
   SET subject = '⌛ 套餐已到期',
       body = '你的「{{plan}}」已于 {{expired_at}} 到期，续费后更新订阅即可恢复，链接不变。'
 WHERE code = 'subscription.expired' AND channel = 'telegram'
   AND subject = '⌛ 套餐已到期'
   AND body = '你的「{{plan}}」已于 {{expired_at}} 到期。续费 {{renew_price}} 即可恢复，链接不变：
{{renew_url}}
{{renew_deadline}} 后不能再原地续费。';

UPDATE notification_templates
   SET subject = '【{{site}}】你的套餐 {{days}} 天后到期',
       body = '你好，

你的「{{plan}}」将在 {{days}} 天后到期（{{expires_at}}）。
到期后节点将停止服务，请及时续费以免影响使用。

{{site}}'
 WHERE code = 'subscription.expiring' AND channel = 'email'
   AND subject = '【{{site}}】你的套餐 {{days}} 天后到期'
   AND body = '你好，

你的「{{plan}}」将在 {{days}} 天后到期（{{expires_at}}），到期后节点会停止服务。

续费 {{renew_price}}，续费后链接不变，不用重新导入。点这里直接续费（没登录会先让你登录）：
{{renew_url}}

过期后到 {{renew_deadline}} 前还能原地续费；过了这个时间旧链接作废，只能重新购买。

{{site}}';

UPDATE notification_templates
   SET subject = '套餐即将到期',
       body = '你的「{{plan}}」将在 {{days}} 天后（{{expires_at}}）到期。到期后节点会停止服务，记得及时续费。'
 WHERE code = 'subscription.expiring' AND channel = 'inapp'
   AND subject = '套餐即将到期'
   AND body = '你的「{{plan}}」将在 {{days}} 天后（{{expires_at}}）到期，到期后节点会停止服务。续费 {{renew_price}}，链接不变，点这条消息直接去续费。过期后到 {{renew_deadline}} 前还能原地续费。';

UPDATE notification_templates
   SET subject = '⏰ 套餐即将到期',
       body = '你的「{{plan}}」将在 {{days}} 天后（{{expires_at}}）到期，记得续费。'
 WHERE code = 'subscription.expiring' AND channel = 'telegram'
   AND subject = '⏰ 套餐即将到期'
   AND body = '你的「{{plan}}」将在 {{days}} 天后（{{expires_at}}）到期。续费 {{renew_price}}，链接不变：
{{renew_url}}
过期后到 {{renew_deadline}} 前还能原地续费。';

UPDATE notification_templates
   SET subject = '【{{site}}】你的套餐已过期 {{days}} 天',
       body = '你好，

你的「{{plan}}」已于 {{expired_at}} 到期，至今已 {{days}} 天。
现在续费，原订阅链接自动恢复，无需重新导入；过期满 30 天后只能重新购买，并需要更换订阅链接。

{{site}}'
 WHERE code = 'subscription.recall' AND channel = 'email'
   AND subject = '【{{site}}】你的套餐已过期 {{days}} 天'
   AND body = '你好，

你的「{{plan}}」已于 {{expired_at}} 到期，至今已 {{days}} 天。

现在续费 {{renew_price}}，原订阅链接自动恢复，不用重新导入。点这里直接续费（没登录会先让你登录）：
{{renew_url}}

{{renew_deadline}} 后不能再原地续费，只能重新购买，并需要更换订阅链接。

{{site}}';

UPDATE notification_templates
   SET subject = '套餐已过期 {{days}} 天',
       body = '你的「{{plan}}」已于 {{expired_at}} 到期。现在续费，原订阅链接自动恢复，无需重新导入；过期满 30 天后只能重新购买。'
 WHERE code = 'subscription.recall' AND channel = 'inapp'
   AND subject = '套餐已过期 {{days}} 天'
   AND body = '你的「{{plan}}」已于 {{expired_at}} 到期。现在续费 {{renew_price}}，原订阅链接自动恢复，不用重新导入。点这条消息直接去续费；{{renew_deadline}} 后只能重新购买。';

UPDATE notification_templates
   SET subject = '🔔 套餐已过期 {{days}} 天',
       body = '你的「{{plan}}」已于 {{expired_at}} 到期，现在续费原链接自动恢复。'
 WHERE code = 'subscription.recall' AND channel = 'telegram'
   AND subject = '🔔 套餐已过期 {{days}} 天'
   AND body = '你的「{{plan}}」已于 {{expired_at}} 到期。现在续费 {{renew_price}}，原链接自动恢复：
{{renew_url}}
{{renew_deadline}} 后只能重新购买。';
