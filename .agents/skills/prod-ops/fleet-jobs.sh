#!/usr/bin/env bash
# 只读看生产的节点升级（prod-ops「节点在线升级」）。以巡检账号跑，参数经 bash -s -- 传：
#   ssh prod-ro 'bash -s' < .agents/skills/prod-ops/fleet-jobs.sh                          收敛的设置，再是没到目标版本的每台机器
#   ssh prod-ro 'bash -s -- jobs <服务器 id> [条数]' < .agents/skills/prod-ops/fleet-jobs.sh  一台服务器最近的升级与退回任务（缺省 10 条，最多 50）
#   ssh prod-ro 'bash -s -- failed [小时数]' < .agents/skills/prod-ops/fleet-jobs.sh         最近没成的任务（缺省 24 小时，最多 100 条）
# 以 root 跑（ssh prod）结果相同。结论（哪台这一拍发、等什么、停没停发）只有面板进程算得出：
# 运维项目用 pandora fleet rollout，开发项目看 serve 日志的「节点收敛」行；这里只有库里记着的版本与任务。
# 只读：库里巡检角色只有这里用到的列的 SELECT（configure-app-role.sql 第 10 节），连接带只读事务与 10 秒超时。
# 不输出机器地址、主机名、任务详情与暂不升的原因（人手写的，可能带地址；巡检角色也读不到，原因在运维项目用 pandora fleet rollout 看）；
# 时间是 UTC。参数校验过才拼进 SQL。
set -euo pipefail
export LC_ALL=C.UTF-8
die() { echo "fleet-jobs.sh: $*" >&2; exit 1; }
if [ "$(id -u)" = 0 ]; then
  pg_cmd=(/opt/pandora/deploy/psql.sh)
else
  pg_cmd=(psql -h /var/run/postgresql -p "$(pg_lsclusters --no-header 2>/dev/null | awk '$1 == 18 && $2 == "main" { print $3 }' || true)" -d pandora)
fi
pg() {
  PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=10s -c timezone=UTC' \
    "${pg_cmd[@]}" -X -q -tA -v ON_ERROR_STOP=1 -F $'\t' -c "$1"
}
ts() { printf "to_char(%s, 'MM-DD HH24:MI:SS')" "$1"; }
# 一条任务一格：类别 状态 原因码 发起时刻（用时；没结束的写到期时刻）
job="j.kind || ' ' || j.status || coalesce(' ' || j.reason_code, '') || ' ' || $(ts j.created_at) ||
     coalesce('（用时 ' || round(extract(epoch FROM j.finished_at - j.created_at)) || ' 秒）', '（到期 ' || $(ts j.deadline_at) || '）')"
# 下线的机器（接入身份全被吊销）不算在役，口径同面板的 RolloutInstances
in_service="s.deleted_at IS NULL
  AND NOT (EXISTS (SELECT 1 FROM server_identities i WHERE i.instance_id = si.id AND i.status = 'revoked')
           AND NOT EXISTS (SELECT 1 FROM server_identities i WHERE i.instance_id = si.id AND i.status IN ('active', 'pending')))"

case "${1:-status}" in
  status)
    echo "== 收敛的设置"
    pg "SELECT format('mode=%s follow=%s 目标=%s（序号 %s，定于 %s） 试点 %s 台 暂不升 %s 台', r.mode, r.follow,
                      coalesce(r.target_version, '-'), coalesce(r.target_serial::text, '-'), coalesce($(ts r.target_since), '-'),
                      cardinality(r.pilots), (SELECT count(*) FROM fleet_rollout_excluded))
          FROM fleet_rollout r"
    echo
    echo "== 在役机器的版本"
    pg "SELECT coalesce(si.agent_version, '没报过') || '：' || count(*) || ' 台'
          FROM servers s JOIN server_instances si ON si.server_id = s.id
         WHERE $in_service GROUP BY si.agent_version ORDER BY count(*) DESC, si.agent_version"
    echo
    echo "== 没到目标版本的机器（服务器名、服务器 id、服务器状态、机器现在的版本、心跳、对这个目标发过几次升级、最近一条任务）"
    pg "SELECT s.name, s.id, s.status, coalesce(si.agent_version, '没报过'),
               CASE WHEN si.last_heartbeat_at IS NULL THEN '没连过'
                    WHEN si.last_heartbeat_at < now() - interval '90 seconds'
                      THEN '离线 ' || date_trunc('second', now() - si.last_heartbeat_at)
                    ELSE '在线' END,
               CASE WHEN e.server_id IS NOT NULL THEN '暂不升' ELSE c.n || ' 次' END,
               coalesce(j.line, '没有任务')
          FROM servers s
          JOIN server_instances si ON si.server_id = s.id
          CROSS JOIN fleet_rollout r
          LEFT JOIN fleet_rollout_excluded e ON e.server_id = s.id
          LEFT JOIN LATERAL (
            SELECT count(*) FILTER (WHERE j.kind = 'upgrade') AS n FROM server_instance_upgrades j
             WHERE j.instance_id = si.id AND j.target_serial = r.target_serial AND j.created_at >= r.target_since) c ON true
          LEFT JOIN LATERAL (
            SELECT $job AS line FROM server_instance_upgrades j
             WHERE j.instance_id = si.id ORDER BY j.created_at DESC, j.id DESC LIMIT 1) j ON true
         WHERE $in_service AND r.target_version IS NOT NULL AND si.agent_version IS DISTINCT FROM r.target_version
         ORDER BY s.name, si.id"
    ;;
  jobs)
    id="${2:-}"
    n="${3:-10}"
    [[ "$id" =~ ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ ]] || die "jobs 要服务器 id（不带参数那一屏的第二列）"
    [[ "$n" =~ ^[0-9]{1,2}$ ]] && [ "$n" -ge 1 ] && [ "$n" -le 50 ] || die "条数要在 1 到 50 之间"
    pg "SELECT j.instance_id, coalesce(j.from_version, '?') || ' → ' || j.target_version || '（序号 ' || j.target_serial || '）', $job
          FROM server_instance_upgrades j WHERE j.server_id = '$id' ORDER BY j.created_at DESC, j.id DESC LIMIT $n"
    ;;
  failed)
    h="${2:-24}"
    [[ "$h" =~ ^[0-9]{1,4}$ ]] || die "小时数要是整数"
    echo "== 按原因码"
    pg "SELECT j.kind, j.status, coalesce(j.reason_code, '-'), count(*) || ' 条', count(DISTINCT j.instance_id) || ' 台'
          FROM server_instance_upgrades j
         WHERE j.created_at >= now() - interval '$h hours' AND j.status IN ('failed', 'rolled_back', 'timed_out')
         GROUP BY 1, 2, 3 ORDER BY count(*) DESC"
    echo
    echo "== 明细（服务器名、服务器 id、目标版本、任务）"
    pg "SELECT s.name, s.id, j.target_version, $job
          FROM server_instance_upgrades j JOIN servers s ON s.id = j.server_id
         WHERE j.created_at >= now() - interval '$h hours' AND j.status IN ('failed', 'rolled_back', 'timed_out')
         ORDER BY j.created_at DESC, j.id DESC LIMIT 100"
    ;;
  *) die "用法：[status] | jobs <服务器 id> [条数] | failed [小时数]" ;;
esac
