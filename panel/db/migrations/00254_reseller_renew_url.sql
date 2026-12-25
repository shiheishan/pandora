-- +goose Up
-- 分销商的续费链接（xiaobai 12-25 定）：他自己店铺的续费页，客户在分销导入页点「去续费」打开；空串 = 不显示按钮。属 reseller 模块。
-- 只收 https；网址格式、控制字符在 reseller service 里校验，这里兜协议与长度。
--
-- 锁与耗时：加一列带常量默认值，PG 11+ 只改目录不重写表；CHECK 要扫一遍已有行核对，耗时与 resellers 行数（分销商人数）成正比。
-- 预检：SELECT count(*) FROM resellers（分销商是人工审核的，量级几十到几百行，毫秒级）。失败回滚：整个迁移一个事务，失败即全部回滚，重跑即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '5min';

ALTER TABLE resellers
  ADD COLUMN renew_url text NOT NULL DEFAULT ''
    CHECK (renew_url = '' OR (renew_url LIKE 'https://%' AND char_length(renew_url) <= 500));

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '5min';

ALTER TABLE resellers DROP COLUMN renew_url;
