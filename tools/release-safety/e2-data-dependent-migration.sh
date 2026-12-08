#!/usr/bin/env bash
# 证据 E2：只有空库的检查（CI 的 up → down → up、rollback-compat 的 e2e 造数）抓不到「遇到真实数据才失败」的迁移；
# 两条迁移的版本第二条失败时，库停在中间（第一条已执行）；用新程序 migrate down 退回，数据与升级前逐字节相同。
# 用真 PostgreSQL 18 与真 pandora。<旧程序> 最高号 220，<新程序> 多两条：00221 加列（成功）、00222 给 order_no 加唯一约束
# （库里有两条同号的挂账案时失败）。
# 用法：bash e2-data-dependent-migration.sh <旧程序> <新程序>
set -euo pipefail
OLD="${1:?旧程序}" NEW="${2:?新程序}"
REPO="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
pw="$(sed -n 's/^POSTGRES_SUPER_PASSWORD=//p' "$REPO/panel/dev/.env")"
port="$(sed -n 's/^POSTGRES_PORT=//p' "$REPO/panel/dev/.env")"
sql() { sudo -n docker exec -i pandora-dev-postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -h 127.0.0.1 -X -qtA -v ON_ERROR_STOP=1 -U postgres -d "$0"' "$1"; }
export PANDORA_ENV=development PANDORA_REDIS_URL=redis://127.0.0.1:1/0
export PANDORA_SECRETS_MASTER_KEY PANDORA_AUTH_PUBLIC_JWT_SECRET PANDORA_AUTH_ADMIN_JWT_SECRET
PANDORA_SECRETS_MASTER_KEY="$(head -c 32 /dev/urandom | base64)"
PANDORA_AUTH_PUBLIC_JWT_SECRET="$(head -c 32 /dev/urandom | base64)"
PANDORA_AUTH_ADMIN_JWT_SECRET="$(head -c 32 /dev/urandom | base64)"
use_db() {
  DB="$1"
  echo "DROP DATABASE IF EXISTS $DB; CREATE DATABASE $DB;" | sql postgres 2>/dev/null
  export PANDORA_DATABASE_MIGRATION_URL="postgres://postgres:${pw}@127.0.0.1:${port}/${DB}?sslmode=disable"
  export PANDORA_DATABASE_URL="$PANDORA_DATABASE_MIGRATION_URL"
}
ver() { echo 'SELECT max(version_id) FROM goose_db_version WHERE is_applied' | sql "$DB"; }
fingerprint() { # 升级会碰到的那张表：行、列、约束
  { echo "SELECT md5(string_agg(t::text, '|' ORDER BY id)) FROM late_payment_cases t;"
    echo "SELECT string_agg(column_name, ',' ORDER BY ordinal_position) FROM information_schema.columns WHERE table_name='late_payment_cases';"
    echo "SELECT string_agg(conname, ',' ORDER BY conname) FROM pg_constraint WHERE conrelid='late_payment_cases'::regclass;"
  } | sql "$DB" | md5sum | cut -c1-12
}

echo "== 1 空库（CI 的做法）：新程序 up → down 两步 → up"
use_db rbs_e2_empty
rc=0
{ "$NEW" migrate up && "$NEW" migrate down --to 220 && "$NEW" migrate up; } >/tmp/e2-empty.log 2>&1 || rc=$?
echo "   退出码 $rc，库里迁移 $(ver)"

echo "== 2 有数据的库：旧程序迁到 220，业务里有两条同一订单号的挂账案（同一订单两次迟到收款）"
use_db rbs_e2_data
"$OLD" migrate up >/tmp/e2-old.log 2>&1
sql "$DB" <<'SQL'
SET session_replication_role = replica;
INSERT INTO late_payment_cases (order_id, order_no, order_status, user_id, payment_id, case_kind, amount, suspense_txn_id)
SELECT uuidv7(), 'SAME-ORDER', 'cancelled', uuidv7(), uuidv7(), 'excess_capture', 5.00, uuidv7() FROM generate_series(1, 2);
SQL
before="$(fingerprint)"
echo "   升级前：迁移 $(ver)，表指纹 $before"
rc=0; "$NEW" migrate up >/tmp/e2-up.log 2>&1 || rc=$?
echo "== 3 新程序 migrate up（升级脚本停服后做的事）：退出码 $rc，库停在 $(ver)"
grep -o 'could not create unique index[^(]*' /tmp/e2-up.log | head -n 1 | sed 's/^/   /'
rc=0; "$NEW" migrate down --to 220 >/tmp/e2-down.log 2>&1 || rc=$?
after="$(fingerprint)"
echo "== 4 upgrade.sh 的自动回滚（新程序 migrate down --to 220）：退出码 $rc，库 $(ver)，表指纹 $after"
[ "$before" = "$after" ] && echo "   与升级前相同：没有丢数据，也没留下半截表结构" || echo "   与升级前不同"
for d in rbs_e2_empty rbs_e2_data; do echo "DROP DATABASE $d;" | sql postgres; done
