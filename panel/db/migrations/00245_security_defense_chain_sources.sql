-- +goose Up
-- 链式组入口的认证来源（PR #309 重做，xiaobai 12-24 定由我们修）。属 security 模块（docs/architecture.md 4.1 的 node_defense_*）。
--
-- 入口连各落地用链路服务账号（uid -1，node 的 chain_link.go），落地节点照常把它记成认证成功的来源、断路器按它保护 7 天；
-- 但在线历史只收正 uid，决策引擎查不到入口的地址。入口停用或换机后，旧地址的最后一次认证滑出候选窗口、异常事件还在，
-- 就被自动封 L4，落地的断路器再整包拒收规则。这张表只记经过节点身份与链路名单校验的服务账号来源和它最近一次在线上报的时刻
-- （真实认证时间，防御小时表的 authenticated 是节点端保护期标记，不能代替）；决策引擎跳过近 7 天在这里出现过的来源，不自动建 L4。
-- 只有 security 的 repo 读写；node 的在线入账经 Defense 端口交地址。IPv4 存 /32，IPv6 存 /64 网段（与防御上报同口径）。
-- 归核心备份：落地节点记得的认证来源不随面板恢复备份清空，只恢复核心后这里也不能是空的。
-- 锁与耗时（整个迁移在一个事务里）：只建一张新表，不碰已有表；瞬间完成。
--   预检：无需。
--   失败回滚：任一步失败整笔回滚，库保持原样，重跑即可。
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';

CREATE TABLE node_defense_chain_sources (
  source    inet PRIMARY KEY CHECK (
              (family(source) = 4 AND masklen(source) = 32)
              OR (family(source) = 6 AND masklen(source) = 64 AND source = network(source))),
  last_seen timestamptz NOT NULL
);

-- 每分钟随在线上报更新最近时间：留出页内空间走同页更新（HOT），照 00200 给 node_defense_auth_sources 的设置
ALTER TABLE node_defense_chain_sources SET (fillfactor = 70, autovacuum_vacuum_scale_factor = 0.02);

-- +goose Down
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '2min';

-- 只是保护记录，退回后旧程序不读它，直接删
DROP TABLE node_defense_chain_sources;
