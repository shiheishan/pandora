#!/usr/bin/env bash
set -euo pipefail
[[ $$ == 1 && $(id -u) == 0 && $(ip -o link show | awk -F ': ' '{print $2}') == lo ]]
mount --make-rprivate /
mount -t tmpfs -o mode=700 tmpfs /mnt
umask 077
export BUILD=$1 PG_CONTAINER=$2
export PANDORA_ENV=development PANDORA_GRPC_NODE_PUBLIC_HOST=127.0.0.1
export PANDORA_HTTP_OPS_SOCKET=/mnt/ops.sock PANDORA_PDND_DIST_DIR=/mnt/opt/pandora/pdnd-dist
export PANDORA_DATABASE_URL='postgres://postgres@127.0.0.1:5432/pandora_upgrade_e2e?sslmode=disable'
export PANDORA_DATABASE_MIGRATION_URL=$PANDORA_DATABASE_URL PANDORA_REDIS_URL=redis://127.0.0.1:6379/0
export PANDORA_SECRETS_MASTER_KEY PANDORA_AUTH_PUBLIC_JWT_SECRET PANDORA_AUTH_ADMIN_JWT_SECRET
PANDORA_SECRETS_MASTER_KEY=$(openssl rand -base64 32)
PANDORA_AUTH_PUBLIC_JWT_SECRET=$(openssl rand -base64 32)
PANDORA_AUTH_ADMIN_JWT_SECRET=$(openssl rand -base64 32)
mkdir -p /mnt/opt/pandora/{bin,deploy}
export PSQL=/mnt/opt/pandora/deploy/psql.sh
cat >"$PSQL" <<'EOF'
#!/bin/bash
exec docker exec -e PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=20s' "$PG_CONTAINER" psql -U postgres -d pandora_upgrade_e2e "$@"
EOF
cat >/mnt/opt/pandora/bin/pandora <<'EOF'
#!/bin/bash
exec "$BUILD/pandora" "$@" --socket "$PANDORA_HTTP_OPS_SOCKET"
EOF
chmod 700 "$PSQL" /mnt/opt/pandora/bin/pandora
for _ in {1..60}; do
  if docker exec "$PG_CONTAINER" pg_isready -h 127.0.0.1 -U postgres -d pandora_upgrade_e2e >/dev/null; then break; fi
  sleep .25
done
[[ $("$PSQL" -XAtc 'SELECT current_database()') == pandora_upgrade_e2e ]]
"$BUILD/pandora" migrate up >/mnt/migrate.log
export ADMIN_EMAIL=upgrade@example.test
printf 'Test-%s!\n' "$(openssl rand -hex 16)" >/mnt/admin-pass
"$BUILD/pandora" admin create --email "$ADMIN_EMAIL" --password-stdin </mnt/admin-pass
"$BUILD/pandora" serve >/mnt/serve.log 2>&1 &
serve=$!
"$BUILD/pandora" worker >/mnt/worker.log 2>&1 &
worker=$!
for _ in {1..60}; do
  kill -0 "$serve" "$worker"
  if curl -fs 127.0.0.1:9000/readyz >/dev/null && curl -fs 127.0.0.1:9001/readyz >/dev/null; then break; fi
  sleep .25
done
if [[ ${3:-normal} == faults ]]; then
  python3 -Bu tests/node-upgrade/faults.py "$serve"
  kill -0 "$worker"
  exit 0
fi
if [[ ${3:-normal} == drain ]]; then
  python3 -Bu tests/node-upgrade/drain.py
  kill -0 "$serve" "$worker"
  exit 0
fi
UPGRADE_DRILL=${3:-normal} python3 -u tests/node-upgrade/check.py
kill -0 "$serve" "$worker"
