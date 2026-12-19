-- verify skill「核验方法」节点程序一行用：就绪服务器的名字、节点端版本（主机器）、心跳在不在、名下启用却没在 running 的节点数。
-- 只读，巡检账号读得到这几列（configure-app-role.sql 第 10 节）。经 ssh prod-ro 的标准输入交给 psql -f -，跑法见 verify skill。
SET statement_timeout = '10s';
SELECT s.name,
       coalesce(s.agent_version, '?'),
       CASE WHEN s.last_heartbeat_at > now() - interval '90 seconds' THEN 'online' ELSE 'offline' END,
       count(n.server_id) FILTER (WHERE n.serving_status = 'active' AND n.runtime_status IS DISTINCT FROM 'running')
  FROM servers s
  LEFT JOIN nodes n ON n.server_id = s.id AND n.deleted_at IS NULL
 WHERE s.deleted_at IS NULL AND s.status IN ('ready', 'draining')
 GROUP BY s.id, s.name, s.agent_version, s.last_heartbeat_at
 ORDER BY 2, 1;
