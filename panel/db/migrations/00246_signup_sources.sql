-- +goose Up
-- identity 模块：注册来源与邀请链接按天的打开次数（营收实验的「先量再动」）。
--
-- user_signup_sources：走完用户端注册的每个新账号一行，记访客第一次落地时带来的来源：来路网站的域名
-- （referrer_host，只记主机名，不记完整网址）、链接上的渠道标记（channel，?from=）、链接上的邀请码（invite_code，
-- 与注册时填的码可以不同）、落地时刻（landed_at，浏览器报的，可能没有）。三样都没有的也记一行（直接访问），
-- 没有行的账号是这张表之前注册的、后台生成的或分销挂靠的。不记 IP，不记完整网址。用户行删不掉（彻底删除只去标识），
-- 外键随用户删只为测试库与将来。
-- invite_visit_days：邀请链接的打开次数按站点时区的日子计（与 invite_codes.visit_count 同一次 +1，同样按 IP 24 小时去重）。
-- 锁与耗时：两张都是新表，不碰已有表的数据；外键检查给 users、invite_codes 加 SHARE ROW EXCLUSIVE，毫秒级。
--   预检：无。
--   失败回滚：整笔回滚，库保持原样，重试即可。
SET LOCAL lock_timeout = '5s';

CREATE TABLE user_signup_sources (
  user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  referrer_host text CHECK (referrer_host ~ '^[a-z0-9][a-z0-9.-]{0,252}$' AND referrer_host !~ '^[0-9.]+$'),
  channel text CHECK (channel ~ '^[a-z0-9][a-z0-9_.-]{0,31}$'),
  invite_code text CHECK (invite_code ~ '^[A-Z0-9]{1,32}$'),
  landed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX user_signup_sources_created_idx ON user_signup_sources (created_at);

CREATE TABLE invite_visit_days (
  invite_code_id uuid NOT NULL REFERENCES invite_codes(id) ON DELETE CASCADE,
  day date NOT NULL,
  visits integer NOT NULL CHECK (visits > 0),
  PRIMARY KEY (invite_code_id, day)
);
CREATE INDEX invite_visit_days_day_idx ON invite_visit_days (day);

-- +goose Down
SET LOCAL lock_timeout = '5s';

DROP TABLE IF EXISTS invite_visit_days;
DROP TABLE IF EXISTS user_signup_sources;
