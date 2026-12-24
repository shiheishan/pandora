# 生产后台接口的登录、请求、登出：node-upgrade.sh 与 prod-admin 的 admin-op.sh 共用这一份（source 进来，不单独执行）。
#
# 经 root 的 SSH（主机别名 prod，先跑 connect.sh）在面板机本机调后台监听 http://127.0.0.1:9001/v1。
# 后台账号取 secret PROD_ADMIN_EMAIL、PROD_ADMIN_PASSWORD：经环境交给 jq 拼请求体，经 ssh 的标准输入交给面板机上的
# curl --config -，不进任何命令行参数；令牌、cookie 同样只在那份配置里。用完调 logout（调用方在 EXIT 里挂上）。
# 登不进（两步验证、人机验证、口令不对、被拦）以退出码 4 结束：停下问 xiaobai，不绕过。
#
# 调用方要先定义 die <消息> [退出码]。

TOKEN='' COOKIE='' HTTP_CODE='' HTTP_BODY=''

# curl 配置文件里双引号串的转义：只有 \ 与 "
cfg_quote() { local s=$1; s=${s//\\/\\\\}; s=${s//\"/\\\"}; printf '%s' "$s"; }

# http <方法> <路径> [请求体] [幂等键]：在面板机上对后台监听发一个请求，结果放进 HTTP_CODE、HTTP_BODY。
# 令牌、口令、cookie 只在 curl 从标准输入读的配置里；HTTP_INCLUDE=1 时 HTTP_BODY 带响应头（登录取 cookie 用）
http() {
  local out
  out="$({
    printf 'url = "http://127.0.0.1:9001/v1%s"\n' "$(cfg_quote "$2")"
    printf 'request = "%s"\n' "$1"
    [ -z "$TOKEN" ] || printf 'header = "Authorization: Bearer %s"\n' "$TOKEN"
    [ -z "${4:-}" ] || printf 'header = "Idempotency-Key: %s"\n' "$(cfg_quote "$4")"
    [ "${HTTP_INCLUDE:-}" != 1 ] || printf 'include\n'
    if [ -n "${3:-}" ]; then
      printf 'header = "Content-Type: application/json"\n'
      printf 'data-binary = "%s"\n' "$(cfg_quote "$3")"
    fi
  } | ssh prod 'curl -sS --max-time 20 --config - -w "\n%{http_code}"')" \
    || die "面板机上的请求没发成（$1 $2）：先跑 connect.sh；连得上就看面板机上 curl 的报错"
  HTTP_CODE="${out##*$'\n'}"
  HTTP_BODY="${out%$'\n'*}"
}

errmsg() { jq -r '.error | "\(.code // "")：\(.message // "")\(if .fields then " " + (.fields | tostring) else "" end)"' <<<"$1" 2>/dev/null || printf '%s' "${1:0:200}"; }

login() {
  [ -n "${PROD_ADMIN_EMAIL:-}" ] && [ -n "${PROD_ADMIN_PASSWORD:-}" ] \
    || die "没有 PROD_ADMIN_EMAIL / PROD_ADMIN_PASSWORD：生产后台账号只在运维项目的 secret 里（加了要 amp orb restart-processes）" 4
  local body head json
  body="$(jq -nc '{email: env.PROD_ADMIN_EMAIL, password: env.PROD_ADMIN_PASSWORD}')"
  HTTP_INCLUDE=1 http POST /auth/login "$body"
  head="${HTTP_BODY%%$'\r\n\r\n'*}" json="${HTTP_BODY#*$'\r\n\r\n'}"
  case "$HTTP_CODE" in
    200) ;;
    401) die "后台登录被拒（401：邮箱或口令不对，或这个账号不是管理员）。不要连着重试（同一账号第 11 次失败起锁 15 分钟），问 xiaobai" 4 ;;
    403) die "后台登录被拒（403 $(errmsg "$json")：账号停用，或防御中心拦了本机来源）。问 xiaobai，不要绕过" 4 ;;
    422) if jq -e '.error.fields.captcha' >/dev/null 2>&1 <<<"$json"; then
           die "后台登录开了人机验证，脚本过不了。停下问 xiaobai 怎么给 AI 一个可用的登录方式，不要绕过" 4
         fi
         die "后台登录被拒（422 $(errmsg "$json")）" 1 ;;
    429) die "后台登录被限频（429）：过 15 分钟再跑一次，不要连着重试" 1 ;;
    *) die "后台登录失败：HTTP $HTTP_CODE $(errmsg "$json")" 1 ;;
  esac
  if [ "$(jq -r '.two_factor_required // false' <<<"$json")" = true ]; then
    die "后台账号开了两步验证，脚本过不了第二步。停下问 xiaobai 怎么给 AI 一个可用的登录方式，不要绕过" 4
  fi
  TOKEN="$(jq -r '.access_token // empty' <<<"$json")"
  [ -n "$TOKEN" ] || die "登录响应里没有令牌" 1
  COOKIE="$(printf '%s\n' "$head" | tr -d '\r' | sed -n 's/^[Ss]et-[Cc]ookie: *\(pandora_admin_rt=[^;]*\).*/\1/p' | tail -n 1)"
}

# 登出：凭 refresh cookie 吊销这次的会话（access 过期也能登出）。在 EXIT 里也跑，失败不改退出码
logout() {
  local c=$COOKIE
  TOKEN='' COOKIE=''
  [ -n "$c" ] || return 0
  printf 'url = "http://127.0.0.1:9001/v1/auth/logout"\nrequest = "POST"\nheader = "Cookie: %s"\n' "$(cfg_quote "$c")" \
    | ssh prod 'curl -sS --max-time 10 --config - -o /dev/null' >/dev/null 2>&1 || true
}

# api：同 http，令牌过期（access 15 分钟）回 401 时重新登录一次再发（在主进程里调：子进程里登的会话登不出）
api() {
  http "$@"
  if [ "$HTTP_CODE" = 401 ]; then logout; login; http "$@"; fi
}
