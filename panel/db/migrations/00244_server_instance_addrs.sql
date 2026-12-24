-- +goose Up
-- 节点机用过的来源地址：节点每次用证书经 gRPC 直连面板建流时，记下这条连接的对端地址。
-- 换机、换弹性 IP 之后，旧地址在防御层还会留一阵事件，而节点仍记得它认证成功过；没有这份记录，自动规则会封掉它，
-- 命中节点本地的认证记录后整包规则被拒收。近 7 天用过的地址因此都算自家（node/service 的 infraAddrs）。
--   seen_at：最后一次确定这台机器在用这个地址的时刻。建流时写；换地址时，上一个地址补到换之前的最后一次心跳。
--   一台机器一个地址一行，超过 30 天没用的在这台机器下次建流时删掉。
-- 回滚兼容：只加新表，旧程序不读不写。
-- 锁与耗时：建空表（外键要 server_instances 的 SHARE ROW EXCLUSIVE 锁，挡写不挡读，瞬间完成）。
-- 预检：SELECT to_regclass('public.server_instance_addrs');（应为 NULL）
-- 失败回滚：整个迁移一个事务，失败整笔回滚，库停在 00243；排查后重试。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';

CREATE TABLE server_instance_addrs (
  instance_id uuid        NOT NULL REFERENCES server_instances (id) ON DELETE CASCADE,
  addr        inet        NOT NULL,
  seen_at     timestamptz NOT NULL,
  PRIMARY KEY (instance_id, addr)
);

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';

DROP TABLE server_instance_addrs;
