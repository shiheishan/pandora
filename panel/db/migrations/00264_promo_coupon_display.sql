-- +goose Up
-- 券在用户端展示（promo）：管理员给一张已有的券勾上展示对象，用户端把当前登录用户用得了的展示券发下去
-- （弹窗一次、选购页顶部横条、点了带着券进确认页）。属 promo 模块，只有 promo 的 repo 读写这四列。
--   show_new     没付过钱的人
--   show_lapsed  付过钱、现在没有生效中套餐的人
--   show_monthly 生效的套餐都是月付、每月付的钱低于这张券门槛的人
--   show_other   其余有生效套餐的人
--   四列都是 false = 不展示（现有的券都是这样）。
-- 发布开关 release.marketing.coupon_offers 种成关：关着时用户端接口回空列表，页面和上一版一样。
-- 四列是带常量缺省值的布尔列，只换程序回滚到不认识它们的旧程序时，旧程序新建的券取缺省值、读写都不受影响。
--
-- 锁与耗时（整个迁移一个事务）：coupons 加四个带常量缺省值的列（PG 11+ 只改目录、不重写表），
--   要 ACCESS EXCLUSIVE，瞬间完成；往 feature_switches 插一行。毫秒级。
-- 预检：无。
-- 失败回滚：任一步失败整笔回滚，库保持原样；lock_timeout 5 秒拿不到锁就失败，重跑即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '1min';

ALTER TABLE coupons
  ADD COLUMN show_new     boolean NOT NULL DEFAULT false,
  ADD COLUMN show_lapsed  boolean NOT NULL DEFAULT false,
  ADD COLUMN show_monthly boolean NOT NULL DEFAULT false,
  ADD COLUMN show_other   boolean NOT NULL DEFAULT false;

INSERT INTO feature_switches (code, enabled, reason) VALUES
  ('release.marketing.coupon_offers', false, '上线验收后打开');

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '1min';

-- 退回后券上的展示对象丢掉（只是展示设置，不动券本身和核销记录），重新上来要在后台再勾一次。
-- 开关的账号名单随开关行级联删（feature_switch_accounts 外键 ON DELETE CASCADE）。
DELETE FROM feature_switches WHERE code = 'release.marketing.coupon_offers';

ALTER TABLE coupons
  DROP COLUMN show_other,
  DROP COLUMN show_monthly,
  DROP COLUMN show_lapsed,
  DROP COLUMN show_new;
