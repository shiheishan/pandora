#!/usr/bin/env bash
# 查、改 orb 里的开发库，一条命令（orb 里没有 psql 客户端，用数据基座容器里的；口令在容器自己的环境变量里，不上命令行）。
# 用法（仓库任意目录）：
#   bash .agents/skills/dev-server/devsql.sh "SELECT status FROM servers"     单条
#   bash .agents/skills/dev-server/devsql.sh < 多语句.sql                     多语句经标准输入
# 输出是 psql -At（竖线分列、不带表头）；出错即停、退出码非 0。只连开发库，生产进库见 prod-ops / data-repair skill。
set -euo pipefail
docker=(docker)
docker info >/dev/null 2>&1 || docker=(sudo docker)
[ "$("${docker[@]}" inspect -f '{{.State.Running}}' pandora-dev-postgres 2>/dev/null)" = true ] ||
  { echo "devsql: 开发库容器 pandora-dev-postgres 没在跑：先跑 bash .agents/skills/dev-server/ensure-dev-server.sh" >&2; exit 1; }
run() { "${docker[@]}" exec -i pandora-dev-postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -h 127.0.0.1 -U postgres -d "$PANDORA_DB" -v ON_ERROR_STOP=1 -X -At'; }
if [ $# -gt 0 ]; then printf '%s\n' "$*" | run; else run; fi
