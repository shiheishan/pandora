#!/usr/bin/env bash
# admin-op.sh 的契约用例：假 ssh 扮面板机上的后台接口，不连生产。
# 管：三类的判定；confirm 不带 --confirmed 被拒；现状变了与计划被改退 8；失败即停；重跑不重复（含发出后断线）；
# 口令不进参数；输出与记录脱敏；总会登出；只从检出里的原路径运行。
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd -P)"
W="$(mktemp -d)"
trap 'rm -rf -- "$W"' EXIT
FAILED=0
# 脚本按自己的路径找检出根与计划目录：搭一个假检出
R="$W/repo"
mkdir -p "$R/.agents/skills/prod-admin" "$R/.agents/skills/prod-ops" "$W/bin"
cp "$HERE/admin-op.sh" "$HERE/routes.json" "$R/.agents/skills/prod-admin/"
cp "$HERE/../prod-ops/admin-api.sh" "$R/.agents/skills/prod-ops/"
AO="$R/.agents/skills/prod-admin/admin-op.sh"
PD="$R/.amp/in/orb-backup/admin-op"

cat >"$W/bin/ssh" <<'PY'
#!/usr/bin/env python3
# 假 ssh：只认 prod 上的 curl --config -，扮后台接口；状态在 $FAKE_DIR/state.json
import json, os, re, sys
W = os.environ["FAKE_DIR"]
args = sys.argv[1:]
for log in (W + "/argv.log", W + "/../argv-all.log"):
    with open(log, "a") as f:
        f.write(" ".join(args) + "\n")
def event(e):
    with open(W + "/events.log", "a") as f:
        f.write(e + "\n")
sc = json.load(open(W + "/scenario.json"))
st = json.load(open(W + "/state.json"))
def save():
    json.dump(st, open(W + "/state.json", "w"))
cmd = args[-1]
if "curl" not in cmd:
    sys.exit("假 ssh 不认识：" + cmd)
def quoted(s):
    v, i = "", 0
    while i < len(s):
        if s[i] == "\\" and i + 1 < len(s):
            v += s[i + 1]; i += 2
        elif s[i] == '"':
            if s[i + 1:].strip():
                sys.exit("假 ssh：配置里引号没转义：" + s)
            return v
        else:
            v += s[i]; i += 1
    sys.exit("假 ssh：配置里引号没闭合：" + s)
cfg = {"header": []}
for line in sys.stdin.read().splitlines():
    m = re.match(r'^(\S+)(?: = "(.*))?$', line)
    k, v = m.group(1), m.group(2)
    if v is not None:
        v = quoted(v)
    if k == "header":
        cfg["header"].append(v)
    else:
        cfg[k] = v
hdr = {h.split(":", 1)[0].lower(): h.split(":", 1)[1].strip() for h in cfg["header"]}
path, method = cfg["url"].split("/v1", 1)[1], cfg["request"]
body = json.loads(cfg["data-binary"]) if "data-binary" in cfg else None
def out(code, b, head=""):
    if "include" in cfg:
        sys.stdout.write("HTTP/1.1 %d X\r\n%s\r\n" % (code, head) + json.dumps(b))
    else:
        sys.stdout.write(json.dumps(b))
    sys.stdout.write("\n%d" % code); sys.exit(0)
if path == "/auth/login":
    event("login")
    if body["password"] != os.environ["PROD_ADMIN_PASSWORD"]:
        event("password-garbled")
    if sc.get("login") == "2fa":
        out(200, {"two_factor_required": True, "challenge": "c"})
    st["token"] = "tok%d" % (st.get("logins", 0) + 1); st["logins"] = st.get("logins", 0) + 1; save()
    out(200, {"access_token": st["token"]}, "Set-Cookie: pandora_admin_rt=sid.%s; Path=/v1/auth; HttpOnly\r\n" % st["token"])
if path == "/auth/logout":
    event("logout " + hdr.get("cookie", "")); sys.exit(0)
if hdr.get("authorization") != "Bearer " + st.get("token", "-"):
    out(401, {"error": {"code": "unauthorized", "message": "需要登录"}})
plans = {p["id"]: p for p in st["plans"]}
if method == "GET" or (method == "POST" and path in ("/users/bulk/preview", "/mail/templates/preview")):
    if path == "/me":
        out(200, {"user_id": "u", "email": "Admin@Example.test"})
    if path == "/plans":
        out(200, {"plans": st["plans"]})
    m = re.match(r"^/plans/([^/]+)$", path)
    if m and m.group(1) in plans:
        out(200, {"plan": plans[m.group(1)]})
    if path == "/settings/signup":
        out(200, st["signup"])
    if path == "/coupons":
        out(200, {"coupons": st["coupons"], "secret_note": {"api_key": "sk-live-SHOULD-NOT-SHOW"}})
    if path == "/users/bulk/preview":
        out(200, {"total": len(st["users"]), "samples": st["users"][:3]})
    if path == "/users?limit=5":
        out(200, {"users": [{"email": u} for u in st["users"]], "webhook_secret": "whsec-SHOULD-NOT-SHOW"})
    out(200, {"path": path})
# 写：幂等键相同就重放，不再执行
key = hdr.get("idempotency-key", "")
idem = st.setdefault("idem", {})
if key and key in idem:
    event("replay %s %s" % (method, path)); out(200, idem[key])
fail = sc.get("fail", {})
if fail.get(method + " " + path, 0) > 0:
    fail[method + " " + path] -= 1; json.dump(sc, open(W + "/scenario.json", "w"))
    event("failed %s %s" % (method, path))
    out(500, {"error": {"code": "internal", "message": "boom"}})
event("write %s %s %s" % (method, path, key))
resp = {"ok": True}
if method == "PUT" and path == "/plans/order":
    st["plans"].sort(key=lambda p: body["ids"].index(p["id"]))
m = re.match(r"^/plans/([^/]+)/sales$", path)
if method == "PUT" and m:
    p = plans[m.group(1)]
    for k in ("visibility", "visible_group_ids", "allow_new_purchase", "allow_renewal", "allow_upgrade", "recommended"):
        p[k] = body[k]
    p["row_version"] += 1
if method == "POST" and path == "/settings/signup":
    st["signup"].update(body)
if method == "POST" and path == "/coupons":
    st["coupons"].append(body); resp = {"coupon": body}
if method == "POST" and path == "/users/bulk/mail":
    resp = {"queued": len(st["users"]), "skipped": 0}
if key:
    idem[key] = resp
save()
if sc.get("drop") == method + " " + path:
    # 请求在面板上做成了，回来的路上断线
    sc.pop("drop"); json.dump(sc, open(W + "/scenario.json", "w"))
    sys.stderr.write("Connection reset\n"); sys.exit(255)
out(200, resp)
PY
chmod 0755 "$W/bin/ssh"

P1=11111111-1111-4111-8111-111111111111 P2=22222222-2222-4222-8222-222222222222 P3=33333333-3333-4333-8333-333333333333
setup() { # [场景 json]
  rm -rf "$W/run" "$PD"; mkdir -p "$W/run"
  jq -n --arg a $P1 --arg b $P2 --arg c $P3 '
    def plan($id; $n): {id: $id, name: $n, row_version: 1, visibility: "public", visible_group_ids: [], allow_new_purchase: true,
      allow_renewal: true, allow_upgrade: true, recommended: false};
    {plans: [plan($a; "A"), plan($b; "B"), plan($c; "C")],
     signup: {email_suffix_whitelist_enabled: true, email_suffixes: ["gmail.com"], ip_limit_enabled: false},
     coupons: [], users: ["customer.one@example.org"]}' >"$W/run/state.json"
  printf "%s" "${1:-"{}"}" >"$W/run/scenario.json"
}
PASS='pa"ss\word 1'
run() { # <期望退出码> <用例名> <参数…>
  local want=$1 name=$2 rc=0; shift 2
  FAKE_DIR="$W/run" PATH="$W/bin:$PATH" PROD_ADMIN_EMAIL=admin@example.test PROD_ADMIN_PASSWORD="$PASS" \
    bash "$AO" "$@" >"$W/run/out" 2>&1 || rc=$?
  if [ "$rc" != "$want" ]; then
    echo "FAIL $name：退出码 $rc，期望 $want"; sed 's/^/    /' "$W/run/out"; FAILED=1; return 1
  fi
  echo "ok   $name"
}
check() { # <用例名> <条件命令…>
  local name=$1; shift
  "$@" >/dev/null || { echo "FAIL $name"; sed 's/^/    /' "$W/run/out"; FAILED=1; }
}
events() { cat "$W/run/events.log" 2>/dev/null || true; }
writes() { events | grep -c "^write $1" || true; }
no_writes() { ! events | grep -q '^write'; }
logins_balanced() { [ "$(events | grep -c '^login$')" = "$(events | grep -c '^logout pandora_admin_rt=sid\.tok')" ]; }
plan_id() { sed -n 's/^admin-op: 计划号 \([0-9a-f]*\)（.*/\1/p' "$W/run/out"; }
class_of() { jq -r ".steps[$1].class" "$PD/$2.json"; }

# step <标题> <方法> <路径> <请求体> [读路径] [pick] [before] [after]：拼一步
step() {
  jq -nc --arg t "$1" --arg m "$2" --arg p "$3" --argjson b "$4" --arg rp "${5:-/plans}" --arg pick "${6:-.}" \
    --arg before "${7:-true}" --arg after "${8:-true}" \
    '{title: $t, summary: ("测试：" + $t), method: $m, path: $p, body: $b, read: {method: "GET", path: $rp, pick: $pick},
      before: $before, after: $after, undo: "测试里不撤"}'
}
steps_file() { # <文件> <步…>
  local f=$1; shift
  printf '%s\n' "$@" | jq -s '{reason: "契约用例：xiaobai 12-24 在 T-test 里要的", steps: .}' >"$f"
}
sales() { # <id> <recommended> [allow_renewal]
  jq -nc --argjson r "$2" --argjson ar "${3:-true}" '{expected_row_version: 1, visibility: "public", visible_group_ids: [],
    allow_new_purchase: true, allow_renewal: $ar, allow_upgrade: true, recommended: $r}'
}

# a 三类的判定
setup
steps_file "$W/a.json" \
  "$(step 排序 PUT /plans/order "{\"ids\": [\"$P3\", \"$P1\", \"$P2\"]}")" \
  "$(step 只标推荐 PUT /plans/$P1/sales "$(sales $P1 true)" /plans/$P1)" \
  "$(step 推荐加停续费 PUT /plans/$P2/sales "$(sales $P2 true false)" /plans/$P2)" \
  "$(step 推荐但读的不是这个套餐 PUT /plans/$P3/sales "$(sales $P3 true)" /plans)" \
  "$(step 后缀 POST /settings/signup '{"email_suffixes": ["gmail.com", "qq.com"]}')" \
  "$(step 后缀加IP限制 POST /settings/signup '{"email_suffixes": ["gmail.com"], "ip_limit_enabled": true}')" \
  "$(step 订阅信息节点 POST /settings/subscription '{"info_nodes": true}')" \
  "$(step 订阅改写地址 POST /settings/subscription '{"host_rewrites": []}')" \
  "$(step 试发给自己 POST /mail/templates/test '{"code": "verify", "channel": "email", "to": " admin@example.TEST"}')" \
  "$(step 试发给别人 POST /mail/templates/test '{"code": "verify", "channel": "email", "to": "someone@example.org"}')"
run 0 "a 出计划" plan "$W/a.json"
A="$(plan_id)"
for c in 0:free 1:free 2:confirm 3:confirm 4:free 5:confirm 6:free 7:confirm 8:free 9:confirm; do
  check "a 第 $((${c%%:*} + 1)) 步是 ${c#*:}" [ "$(class_of "${c%%:*}" "$A")" = "${c#*:}" ]
done
check "a 出计划不写" no_writes
check "a 用完登出" logins_balanced
check "a 计划给 prod-guard 的四个字段都在" jq -e '[.steps[] | .method, .path, .class, .summary | strings] | length == 40' "$PD/$A.json"
setup
steps_file "$W/a2.json" \
  "$(step 券 POST /coupons '{"code": "X", "type": "percent", "value": 20}' /coupons)" \
  "$(step 改支付 PUT /payment-providers/main '{"methods": ["wxpay", "alipay"], "key": ""}')" \
  "$(step 删套餐 DELETE /plans/$P1 null)" \
  "$(step 群发 POST /users/bulk/mail '{"filter": {"q": "x"}, "subject": "s", "body": "b"}')" \
  "$(step 加余额 POST /users/$P1/balance '{"amount": 100}')"
run 0 "a 钱、发信、动用户、DELETE 都要本人点" plan "$W/a2.json"
A2="$(plan_id)"
check "a 五步都是 confirm" jq -e '[.steps[].class] == ["confirm", "confirm", "confirm", "confirm", "confirm"]' "$PD/$A2.json"
for r in "PUT /payment-providers/main {\"key\":\"sk-live-1\"}" "POST /me/password {\"password\":\"x\"}" \
  "POST /users/$P1/reset-password {}" "POST /auth/login/second-factor {}" "POST /users/$P1/two-factor/reset {}" \
  "POST /settings/mail {\"smtp\":{\"password\":\"p\"}}" "POST /servers/$P1/bootstrap-token {}"; do
  setup
  read -r m p b <<<"$r"
  steps_file "$W/r.json" "$(step 拒绝 "$m" "$p" "$b")"
  run 5 "a 一律拒绝：$m $p" plan "$W/r.json" && check "a 拒绝时没出计划文件" bash -c '! ls "$0"/*.json >/dev/null 2>&1' "$PD"
done
check "a 拒绝时输出里没有密钥" bash -c '! grep -q "sk-live-1" "$0"' "$W/run/out"
setup
steps_file "$W/v.json" "$(step 路径穿越 POST /settings/../users/x/balance '{}')"
run 64 "a 路径带 .. 不合格" plan "$W/v.json"
steps_file "$W/v.json" "$(step 读不是只读的POST PUT /plans/order '{"ids": []}')"
jq '.steps[0].read = {method: "POST", path: "/users/bulk/mail"}' "$W/v.json" >"$W/v2.json"
run 64 "a 别的 POST 不能当读现状" plan "$W/v2.json"
jq '.steps[0].read.pick = "env.PROD_ADMIN_PASSWORD"' "$W/v.json" >"$W/v3.json"
run 0 "a jq 表达式拿不到环境里的口令" plan "$W/v3.json"
check "a 口令不在输出里" bash -c '! grep -q "pa.ss" "$0"' "$W/run/out"
jq '.reason = ""' "$W/v.json" >"$W/v4.json"
run 64 "a 没写来由不合格" plan "$W/v4.json"
jq '.steps[0].before = ".plans[0].recommended == true"' "$W/v.json" >"$W/v5.json"
run 9 "a 旧值条件不满足：不出计划" plan "$W/v5.json"

# b confirm 不带 --confirmed 被拒，带了才做
setup
steps_file "$W/b.json" "$(step 券 POST /coupons '{"code": "WINTER", "type": "percent", "value": 20}' /coupons '[.coupons[].code]' '. == []' '. == ["WINTER"]')"
run 0 "b 出计划" plan "$W/b.json"; B="$(plan_id)"
: >"$W/run/events.log"
run 6 "b 不带 --confirmed：拒绝" apply "$B"
check "b 什么都没做，也没登录" bash -c '! grep -q "^write\|^login" "$0"' "$W/run/events.log"
check "b 说明要带 --confirmed" grep -q -- '--confirmed' "$W/run/out"
run 64 "b 别的写法不算确认" apply "$B" --confirmed=yes
run 0 "b 带 --confirmed：做" apply "$B" --confirmed
check "b 写了一次" [ "$(writes 'POST /coupons')" = 1 ]
run 0 "b 再 apply：已做完，不再发" apply "$B" --confirmed
check "b 还是一次" [ "$(writes 'POST /coupons')" = 1 ]
check "b 用完登出" logins_balanced

# c 现状变了退 8、计划文件被改退 8
setup
steps_file "$W/c.json" "$(step 只标推荐 PUT /plans/$P1/sales "$(sales $P1 true)" /plans/$P1 '.plan | {recommended, row_version}' '.recommended == false' '.recommended == true')"
run 0 "c 出计划" plan "$W/c.json"; C="$(plan_id)"
jq '.plans[0].row_version = 5' "$W/run/state.json" >"$W/run/s" && mv "$W/run/s" "$W/run/state.json"
run 8 "c 出计划后有人改过：退 8" apply "$C"
check "c 什么都没做" no_writes
check "c 退 8 也登出" logins_balanced
jq '.plans[0].row_version = 1' "$W/run/state.json" >"$W/run/s" && mv "$W/run/s" "$W/run/state.json"
jq '.steps[0].body.allow_renewal = false' "$PD/$C.json" >"$W/t" && mv "$W/t" "$PD/$C.json"
run 8 "c 计划文件被改过：退 8" apply "$C"
check "c 改过的计划没执行" no_writes
run 8 "c 没有这个计划：退 8" apply 0123456789abcdef
run 64 "c 计划号不合格" apply '../x'

# d 失败即停，打印做了哪几步、怎么撤；修好后重跑不重复
setup '{"fail": {"POST /settings/signup": 1}}'
steps_file "$W/d.json" \
  "$(step 排序 PUT /plans/order "{\"ids\": [\"$P3\", \"$P1\", \"$P2\"]}" /plans '[.plans[].id]' "$(jq -nc --arg a $P1 --arg b $P2 --arg c $P3 '[$a, $b, $c]' | sed 's/^/. == /')" '.[0] == "'$P3'"')" \
  "$(step 后缀 POST /settings/signup '{"email_suffixes": ["gmail.com", "qq.com"]}' /settings/signup .email_suffixes '. == ["gmail.com"]' '. == ["gmail.com", "qq.com"]')" \
  "$(step 订阅信息节点 POST /settings/subscription '{"info_nodes": true}' /settings/subscription)"
run 0 "d 出计划" plan "$W/d.json"; D="$(plan_id)"
run 1 "d 第 2 步失败：停" apply "$D"
check "d 第 1 步做了、第 3 步没做" bash -c '[ "$(grep -c "^write PUT /plans/order" "$0")" = 1 ] && ! grep -q "^write POST /settings/subscription" "$0"' "$W/run/events.log"
check "d 列出做完的步骤和撤法" bash -c 'grep -q "1. 排序：做完；撤回：测试里不撤" "$0" && grep -q "3. 订阅信息节点：没做" "$0"' "$W/run/out"
check "d 失败也登出" logins_balanced
run 0 "d 修好后重跑：接着做" apply "$D"
check "d 第 1 步没做第二遍（也没靠面板重放）" bash -c '[ "$(grep -c "^write PUT /plans/order" "$0")" = 1 ] && ! grep -q "^replay" "$0"' "$W/run/events.log"
check "d 第 2、3 步各一次" bash -c '[ "$(grep -c "^write POST /settings/signup" "$0")" = 1 ] && [ "$(grep -c "^write POST /settings/subscription" "$0")" = 1 ]' "$W/run/events.log"
check "d 每个写请求都带幂等键" bash -c '! grep "^write" "$0" | grep -qv " admin-op-'"$D"'-[0-9]$"' "$W/run/events.log"
check "d 记录写了改前改后" bash -c 'grep -q "状态：做完" "$0" && grep -q "改后：" "$0"' "$PD/$D.record.md"

# e 发出后断线：重跑核对结果条件成立就不再发；不成立且现状没变就用同一个幂等键再发
setup '{"drop": "PUT /plans/order"}'
steps_file "$W/e.json" \
  "$(step 排序 PUT /plans/order "{\"ids\": [\"$P3\", \"$P1\", \"$P2\"]}" /plans '[.plans[].id]' 'length == 3' '.[0] == "'$P3'"')" \
  "$(step 后缀 POST /settings/signup '{"email_suffixes": ["gmail.com", "qq.com"]}' /settings/signup .email_suffixes '. == ["gmail.com"]' '. == ["gmail.com", "qq.com"]')"
run 0 "e 出计划" plan "$W/e.json"; E="$(plan_id)"
run 1 "e 第 1 步发出后断线" apply "$E"
check "e 标成结果不确定" grep -q '已发出、结果不确定' "$W/run/out"
run 0 "e 重跑：第 1 步已做成，不再发" apply "$E"
check "e 排序只写了一次、没有重放" bash -c '[ "$(grep -c "^write PUT /plans/order" "$0")" = 1 ] && ! grep -q "^replay" "$0"' "$W/run/events.log"
check "e 第 2 步做了" [ "$(writes 'POST /settings/signup')" = 1 ]
setup '{"drop": "POST /users/bulk/mail"}'
jq -n '{reason: "契约用例：xiaobai 12-24 在 T-test 里要的", steps: [{title: "群发", summary: "群发 1 人", method: "POST", path: "/users/bulk/mail",
  body: {filter: {q: "customer"}, subject: "s", body: "b"}, read: {method: "POST", path: "/users/bulk/preview", body: {filter: {q: "customer"}}, pick: ".total"},
  before: ". == 1", after: "$response.queued == 1", undo: "发出去撤不回"}]}' >"$W/e2.json"
run 0 "e 群发出计划（只读 POST 当读现状）" plan "$W/e2.json"; E2="$(plan_id)"
check "e 群发是 confirm" [ "$(class_of 0 "$E2")" = confirm ]
run 1 "e 群发发出后断线" apply "$E2" --confirmed
run 0 "e 重跑：现状没变，用同一个幂等键再发，面板重放、不发第二遍" apply "$E2" --confirmed
check "e 群发只执行了一次" bash -c '[ "$(grep -c "^write POST /users/bulk/mail" "$0")" = 1 ] && [ "$(grep -c "^replay POST /users/bulk/mail" "$0")" = 1 ]' "$W/run/events.log"

# f 口令不进参数、输出脱敏、两步验证停下
check "f 口令不在任何命令行参数里（全部用例）" bash -c '[ -s "$0" ] && ! grep -q "pa.ss" "$0"' "$W/argv-all.log"
check "f 口令经配置转义后原样到达" bash -c '! grep -q password-garbled "$0"' "$W/run/events.log"
setup
run 0 "f get 列用户" get '/users?limit=5'
check "f 邮箱打了掩码" bash -c '! grep -q "customer.one@" "$0" && grep -q "cu\*\*\*ne@example.org" "$0"' "$W/run/out"
check "f 密钥类字段打了掩码" bash -c '! grep -q "whsec-SHOULD-NOT-SHOW" "$0"' "$W/run/out"
run 0 "f get 嵌套的密钥字段" get /coupons
check "f 嵌套的也打了掩码" bash -c '! grep -q "SHOULD-NOT-SHOW" "$0"' "$W/run/out"
run 64 "f get 路径不合格" get '/plans/../me'
steps_file "$W/f.json" "$(step 群发 POST /users/bulk/mail '{"filter": {"q": "customer.one@example.org"}, "subject": "s", "body": "b"}')"
run 0 "f 出计划" plan "$W/f.json"; F="$(plan_id)"
check "f 计划输出里邮箱打了掩码" bash -c '! grep -q "customer.one@" "$0"' "$W/run/out"
run 0 "f 做" apply "$F" --confirmed
check "f 记录里邮箱打了掩码" bash -c '! grep -q "customer.one@" "$0"' "$PD/$F.record.md"
check "f 用完登出" logins_balanced
setup '{"login": "2fa"}'
run 4 "f 两步验证：停下" get /plans

# g 守卫探测：真跑起来就是守卫不在岗，退 9、不发任何请求
setup
run 9 "g guard-probe 退 9" guard-probe
check "g guard-probe 什么都没连" bash -c '[ ! -s "$0" ] && [ ! -s "$1" ]' "$W/run/events.log" "$W/run/argv.log"
check "g guard-probe 说清楚" grep -q 'prod-guard 没有拦下这条探测' "$W/run/out"

# g 只从检出里的原路径运行
cp "$AO" "$W/admin-op.sh"
setup
rc=0; FAKE_DIR="$W/run" PATH="$W/bin:$PATH" bash "$W/admin-op.sh" get /plans >"$W/run/out" 2>&1 || rc=$?
check "g 拷到别处就不跑" [ "$rc" = 64 ]
check "g 也没登录" bash -c '! grep -qs "^login" "$0"' "$W/run/events.log"

[ "$FAILED" = 0 ] && echo "admin-op_test: 全部通过" || { echo "admin-op_test: 有失败"; exit 1; }
