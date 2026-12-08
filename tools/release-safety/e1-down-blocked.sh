#!/usr/bin/env bash
# 证据 E1：要退迁移的回滚，在真实数据上可能根本退不动。
# 用真 PostgreSQL 18（orb 的数据基座）与本仓库编出的真 pandora，在一个一次性库上：
#   1 迁到 219（生产升级前的状态）→ 2 升到 220（v2026.12.1796718207 带的迁移）→ 3 业务上出现一条「退款先于付款」挂账案
#   → 4 按 install 路径的回滚做法 migrate down --to 219 → 看结果；5 对照：只换程序的回滚不跑 down，库不动
# 用法：bash e1-down-blocked.sh <pandora 程序>
set -euo pipefail
BIN="${1:?pandora 程序}"
DB=rbs_e1
REPO="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
pw="$(sed -n 's/^POSTGRES_SUPER_PASSWORD=//p' "$REPO/panel/dev/.env")"
port="$(sed -n 's/^POSTGRES_PORT=//p' "$REPO/panel/dev/.env")"
sql() { sudo -n docker exec -i pandora-dev-postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -h 127.0.0.1 -X -qtA -v ON_ERROR_STOP=1 -U postgres -d "$0"' "$1"; }
echo "DROP DATABASE IF EXISTS $DB; CREATE DATABASE $DB;" | sql postgres
export PANDORA_ENV=development
export PANDORA_DATABASE_MIGRATION_URL="postgres://postgres:${pw}@127.0.0.1:${port}/${DB}?sslmode=disable"
export PANDORA_DATABASE_URL="$PANDORA_DATABASE_MIGRATION_URL" PANDORA_REDIS_URL=redis://127.0.0.1:1/0
export PANDORA_SECRETS_MASTER_KEY PANDORA_AUTH_PUBLIC_JWT_SECRET PANDORA_AUTH_ADMIN_JWT_SECRET
PANDORA_SECRETS_MASTER_KEY="$(head -c 32 /dev/urandom | base64)"
PANDORA_AUTH_PUBLIC_JWT_SECRET="$(head -c 32 /dev/urandom | base64)"
PANDORA_AUTH_ADMIN_JWT_SECRET="$(head -c 32 /dev/urandom | base64)"
ver() { echo 'SELECT max(version_id) FROM goose_db_version WHERE is_applied' | sql "$DB"; }

"$BIN" migrate up >/tmp/e1-up.log 2>&1
echo "1+2 迁到最新：库里迁移 $(ver)"
[ "$(ver)" = 220 ] || { echo "这个程序的最高号不是 220，证据不适用"; exit 1; }
# 3 一条退款先于付款的挂账案。外键要的订单、付款、账本行与本证据无关，以超级用户关掉触发器写入（只为造出这一行）
sql "$DB" <<'SQL'
SET session_replication_role = replica;
INSERT INTO late_payment_cases (order_id, order_no, order_status, user_id, payment_id, case_kind, amount, suspense_txn_id)
VALUES (uuidv7(), 'E1-ORDER', 'cancelled', uuidv7(), uuidv7(), 'refund_before_success', 9.90, uuidv7());
SQL
echo "3 出现一条 refund_before_success 挂账案"
rc=0
"$BIN" migrate down --to 219 >/tmp/e1-down.log 2>&1 || rc=$?
echo "4 退迁移回滚（install 回上一版、upgrade 在没有回滚兼容结论时都这样做）：退出码 $rc，库里迁移 $(ver)"
grep -m1 -o '已有 refund_before_success[^"]*' /tmp/e1-down.log | head -c 200; echo
echo "5 只换程序的回滚不跑 down：库停在 $(ver)，挂账案 $(echo "SELECT count(*) FROM late_payment_cases WHERE case_kind='refund_before_success'" | sql "$DB") 条照旧在"
echo "DROP DATABASE $DB;" | sql postgres
[ "$rc" != 0 ]
