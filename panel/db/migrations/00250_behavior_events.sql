-- +goose Up
-- behavior 模块：用户端站内行为事件（xiaobai 2026-12-24 要：记录用户在站内看了什么、点了什么，据此定营销策略；
-- 记什么、口径怎么对齐与营收线程商量过）。先上「记」这一层，后台的分析页面随后再加。
--
-- behavior_events：浏览器报上来的每个事件一行，只有属主模块 behavior 的 repo 读写。记的是「谁在什么时候做了哪一种事」：
--   visitor_id 浏览器里随机生成的访客号（不是账号：清存储、开无痕、换设备都会换一个，所以访客数不是人数）；
--   user_id 登录着时由服务端按会话填，匿名时为空。两样各存各的，写下以后不回头改：一个浏览器会登好几个账号（一家人、
--     分销商的店主），匿名行为归给谁在读的时候定（这个访客号上之后最早出现的账号），不在写的时候改历史；
--   kind 事件种类，code 这一种事件的短代号（页面、链接上的渠道标记），plan_id、subscription_id、order_id 是事件说的
--     那个套餐、那份订阅、那张订单，value 一个非负整数。各种类用哪几列由 Go 的事件清单定（behavior/service/events.go）；
--   device 服务端从 UA 归出来的设备类别（系统.浏览器家族，如 android.wechat；自报是爬虫的记 bot），UA 原文不存。
--   不记 IP、不记 UA 原文、不记完整网址、不记任何输入内容：这张表里没有这些列。
-- kind、code、device 在库里只核形状，不列枚举：清单在 Go 里是唯一的一份，加一种事件不用在一张只增的大表上换 CHECK。
-- plan_id、subscription_id、order_id 来自浏览器，不建外键：建了就得在不可信的上报口上逐批查别的模块的表，查不到还会让整批
--   落不了库；读的时候经属主模块按 id 批量对，对不上的不算。user_id 是服务端填的，建外键。
--   用户行删不掉（彻底删除只去标识，那时这张表里他的行由 purge_user_data 清，见 00251），外键随用户删只为测试库与将来。
-- 表只增不改：每天的保留期任务按后台「数据保留」分批删旧行（缺省 90 天）。不挂 deny_mutation：它是遥测不是证据，
--   清理与彻底删除都要 DELETE，不值得为它加 SECURITY DEFINER 清理函数。
--
-- behavior.tracking：行为记录的总开关。种成关：会留下用户行踪的功能新装与升级后缺省都不工作，管理员在后台打开才开始记
--   （用户 2026-11-30 定，先例 00209）。关着时上报口照样回成功，只是不落库。
--
-- 锁与耗时：新表，不碰已有表的数据；外键检查给 users 加 SHARE ROW EXCLUSIVE，毫秒级。feature_switches 只有十几行，INSERT 瞬间完成。
--   预检：无。
--   失败回滚：整笔回滚，库保持原样，重试即可。
SET LOCAL lock_timeout = '5s';

CREATE TABLE behavior_events (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  at              timestamptz NOT NULL,
  visitor_id      uuid NOT NULL,
  user_id         uuid REFERENCES users(id) ON DELETE CASCADE,
  kind            text NOT NULL CHECK (kind ~ '^[a-z][a-z0-9_]{1,31}$'),
  code            text CHECK (code ~ '^[a-z0-9][a-z0-9_.-]{0,47}$'),
  plan_id         uuid,
  subscription_id uuid,
  order_id        uuid,
  value           integer CHECK (value >= 0),
  device          text NOT NULL CHECK (device ~ '^[a-z0-9][a-z0-9_.-]{0,31}$')
);
-- 保留期清理：按时间
CREATE INDEX behavior_events_at_idx ON behavior_events (at);
-- 按种类看一段时间（哪些人到过续费页、每个渠道标记带来多少次落地）
CREATE INDEX behavior_events_kind_idx ON behavior_events (kind, at);
-- 一个账号的行为（到期前后回没回站、个人时间线）与彻底删除时按账号清
CREATE INDEX behavior_events_user_idx ON behavior_events (user_id, at DESC, id DESC) WHERE user_id IS NOT NULL;
-- 匿名行为归人：按访客号找它之后最早出现的账号
CREATE INDEX behavior_events_visitor_idx ON behavior_events (visitor_id, at);

INSERT INTO feature_switches (code, enabled, reason) VALUES
  ('behavior.tracking', false, '缺省关闭：要记录用户的站内行为时在后台打开');

-- +goose Down
SET LOCAL lock_timeout = '5s';

DELETE FROM feature_switches WHERE code = 'behavior.tracking';
DROP TABLE IF EXISTS behavior_events;
