-- +goose Up
-- 分销商的续费链接也收 http（xiaobai 12-25 定：有的店铺没有 https；客户打开店铺前提醒没有加密）。属 reseller 模块。
-- 只放宽 00254 的 CHECK：协议多收 http，长度上限不变；上一版程序照常读写。
--
-- 锁与耗时：换 CHECK 拿 resellers 的 ACCESS EXCLUSIVE 锁并扫一遍已有行，耗时与行数（分销商人数）成正比。
-- 预检：SELECT count(*) FROM resellers（分销商是人工审核的，量级几十到几百行，毫秒级）。失败回滚：整个迁移一个事务，失败即全部回滚，重跑即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '5min';

ALTER TABLE resellers DROP CONSTRAINT resellers_renew_url_check;
ALTER TABLE resellers ADD CONSTRAINT resellers_renew_url_check
  CHECK (renew_url = '' OR ((renew_url LIKE 'https://%' OR renew_url LIKE 'http://%') AND char_length(renew_url) <= 500));

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '5min';

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM resellers WHERE renew_url LIKE 'http://%') THEN
    RAISE EXCEPTION '有分销商填了 http 的续费链接，旧约束只收 https；先在后台清掉这些续费链接再退';
  END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE resellers DROP CONSTRAINT resellers_renew_url_check;
ALTER TABLE resellers ADD CONSTRAINT resellers_renew_url_check
  CHECK (renew_url = '' OR (renew_url LIKE 'https://%' AND char_length(renew_url) <= 500));
