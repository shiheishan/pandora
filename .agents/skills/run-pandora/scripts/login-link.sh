#!/usr/bin/env bash
# 给用户端假后端发一条「点开就登录好」的预览链接，发给用户在自己的浏览器里看。
# 用法：bash .agents/skills/run-pandora/scripts/login-link.sh [邮箱]（缺省 user@example.test，口令不用给）
# 做法：调假后端的邮件链接登录（POST v1/auth/mail-link/start），再从只有假后端才有的 GET /__mock/mail-link
# 取出这次签发的令牌，拼成 <预览地址>/#/mail-login/<令牌>。链接 15 分钟有效、只能用一次，打开后停在「我的套餐」。
# 同一邮箱 15 分钟最多签 3 条（超了回 429，等一会儿或 amp orb service restart customer-mock）。
# 只管用户端：后台假后端没有邮件链接登录；真面板用 dev-server skill 的 /__dev/login。
set -euo pipefail

EMAIL=${1:-user@example.test}
PORT=${PORT:-5181}
REPO=$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)
PORTAL_JSON="$REPO/.amp/portals/customer-mock.json"

[[ -f $PORTAL_JSON ]] || { echo "没有 $PORTAL_JSON：先在仓库根跑 amp orb services ensure" >&2; exit 1; }
BASE=$(jq -r '.links[0].url' "$PORTAL_JSON")

code=$(curl -s -o /tmp/login-link.out -w '%{http_code}' -X POST "http://localhost:$PORT/v1/auth/mail-link/start" \
  -H 'Content-Type: application/json' --data-binary "$(jq -nc --arg e "$EMAIL" '{email:$e}')")
[[ $code == 200 ]] || { echo "签发失败（HTTP $code）：$(cat /tmp/login-link.out)" >&2; exit 1; }

TOKEN=$(curl -s "http://localhost:$PORT/__mock/mail-link" | jq -r '.token // empty')
[[ -n $TOKEN ]] || { echo "没拿到令牌：$EMAIL 可能不是假后端的账号（见 panel/frontend/dev/mock-api.ts 的 MOCK_ACCOUNTS）" >&2; exit 1; }

echo "${BASE%/}/#/mail-login/$TOKEN"
echo "（$EMAIL，15 分钟内有效、只能用一次，到 $(date -d '+15 min' '+%H:%M %Z')）" >&2
