-- +goose Up
-- 分销商自定义导入页加群按钮的文字（xiaobai 12-25 转分销商的需求）：空串 = 用缺省的「加入 Telegram 群」。
-- 只在填了群链接（telegram_url）时显示；去空白、不许控制字符在 reseller service 里校验，这里只兜长度。
--
-- 锁与耗时：加一列带常量默认值，PG 11+ 只改目录不重写表；CHECK 要扫一遍已有行核对，耗时与 resellers 行数（分销商人数）成正比。
-- 预检：SELECT count(*) FROM resellers（分销商是人工审核的，量级几十到几百行，毫秒级）。失败回滚：整个迁移一个事务，失败即全部回滚，重跑即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '5min';

ALTER TABLE resellers
  ADD COLUMN telegram_label text NOT NULL DEFAULT '' CHECK (char_length(telegram_label) <= 20);

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '5min';

ALTER TABLE resellers DROP COLUMN telegram_label;
