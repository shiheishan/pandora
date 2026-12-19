#!/usr/bin/env bash
# node-upgrade.sh 的契约用例：假 ssh（扮面板机上的后台接口、server_instance_upgrades，与节点机），不连生产。
# 管：登不进后台（两步验证、人机验证）停下不发起；口令只走标准输入且转义正确、用完登出；rollback 先经通道退回、退不了再装回 .prev；
# 各自的退出码。
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd -P)"
NU="${NODE_UPGRADE_SH:-$HERE/node-upgrade.sh}"
W="$(mktemp -d)"
trap 'rm -rf -- "$W"' EXIT
FAILED=0
mkdir -p "$W/bin"

cat >"$W/bin/ssh" <<'PY'
#!/usr/bin/env python3
# 假 ssh：prod 上的 curl --config - / 清单 / psql，与 root@<节点> 的 bash -s
import hashlib, json, os, re, subprocess, sys
W = os.environ["FAKE_DIR"]
def sha(v): return hashlib.sha256((v + "\n").encode()).hexdigest()
GOOD, BAD = sha("good"), sha("bad")
args = sys.argv[1:]
with open(W + "/argv.log", "a") as f:
    f.write(" ".join(args) + "\n")
def jload(n):
    return json.load(open(W + "/" + n))
def jsave(n, v):
    json.dump(v, open(W + "/" + n, "w"))
sc, st = jload("scenario.json"), jload("state.json")
def event(e):
    with open(W + "/events.log", "a") as f:
        f.write(e + "\n")
cmd = args[-1]
if any(a.startswith("root@") for a in args):
    # 假节点机：在 $FAKE_DIR/node 下照真脚本跑（NODE_ROOT），现在装的是 node_cur、.prev 是 node_prev（缺省 bad、good；node_fail 没有 .prev）
    script = sys.stdin.read()
    event("node-rollback")
    root = W + "/node"
    b = root + "/usr/local/bin/pandora-native"
    if not os.path.exists(b):
        for d in ("/usr/local/bin", "/var/lib/pandora-native-upgrade", "/var/lib/pandora-native/upgrade"):
            os.makedirs(root + d, exist_ok=True)
        open(b, "w").write(sc.get("node_cur", "bad") + "\n"); os.chmod(b, 0o755)
        if not sc.get("node_fail"):
            open(b + ".prev", "w").write(sc.get("node_prev", "good") + "\n"); os.chmod(b + ".prev", 0o755)
    p = subprocess.run(["bash", "-c", cmd], input=script, text=True, capture_output=True, env=dict(os.environ, NODE_ROOT=root))
    sys.stdout.write(p.stdout + p.stderr)
    if p.returncode == 0:
        for s in st["servers"]:
            if s["id"] == sc["rollback_id"]:
                s["binary_sha256"], s["heartbeat_online"] = hashlib.sha256(open(b, "rb").read()).hexdigest(), True
        jsave("state.json", st)
    sys.exit(p.returncode)
if "/* revert target */" in cmd:
    # 主机器最近一次成功升级之前的那一版：缺省 good；no_target 时没有记录
    if sc.get("rollback_id") and not sc.get("no_target"):
        print("v8\t" + ("-" if sc.get("no_from_sha") else GOOD))
    sys.exit(0)
if "/* reverts */" in cmd:
    for line in sc.get("revert_rows", []):
        print(line)
    sys.exit(0)
if "/* machines */" in cmd:
    if sc.get("machines_fail"):
        print("psql: error: connection refused"); sys.exit(2)
    print(sc.get("machines", 1)); sys.exit(0)
if "psql.sh" in cmd:
    print("s1 | VM-1（主） | succeeded | - | - | v8 | v9 | 12-10 10:00 | 12-10 10:03"); sys.exit(0)
if "curl" not in cmd:
    sys.exit("假 ssh 不认识：" + cmd)
def quoted(s):
    # 像 curl 读配置一样：反斜杠转义下一个字符，第一个没转义的双引号就是结尾，后面不许再有东西
    v, i = "", 0
    while i < len(s):
        if s[i] == "\\" and i + 1 < len(s):
            v += {"t": "\t", "n": "\n", "r": "\r", "v": "\v"}.get(s[i + 1], s[i + 1]); i += 2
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
def out(code, body, head=""):
    if "include" in cfg:
        sys.stdout.write("HTTP/1.1 %d X\r\n%s\r\n" % (code, head) + json.dumps(body))
    else:
        sys.stdout.write(json.dumps(body))
    sys.stdout.write("\n%d" % code); sys.exit(0)
if path == "/auth/login":
    body = json.loads(cfg["data-binary"])
    event("login")
    if body["password"] != os.environ["PROD_ADMIN_PASSWORD"]:
        event("password-garbled")
    if sc.get("login") == "2fa":
        out(200, {"two_factor_required": True, "challenge": "c", "expires_in": 300})
    if sc.get("login") == "captcha":
        out(422, {"error": {"code": "validation_failed", "message": "x", "fields": {"captcha": "人机验证未通过，请重试"}}})
    st["token"] = "tok%d" % (st.get("logins", 0) + 1); st["logins"] = st.get("logins", 0) + 1; jsave("state.json", st)
    out(200, {"access_token": st["token"], "token_type": "Bearer", "expires_in": 900, "user_id": "u"},
        "Set-Cookie: pandora_admin_rt=sid.0.%s; Path=/v1/auth; HttpOnly\r\n" % st["token"])
if path == "/auth/logout":
    event("logout " + hdr.get("cookie", "")); sys.exit(0)
if hdr.get("authorization") != "Bearer " + st.get("token", "-"):
    out(401, {"error": {"code": "unauthorized", "message": "需要登录"}})
if method == "GET" and path == "/servers":
    st["gets"] = st.get("gets", 0) + 1
    if st["gets"] == sc.get("expire_at_get"):
        st["token"] = "expired"; jsave("state.json", st)
        out(401, {"error": {"code": "unauthorized", "message": "需要登录"}})
    for s in st["servers"]:
        job = s.get("last_upgrade")
        if job and job["status"] == "succeeded" and sc.get("outcome", {}).get(s["id"]) == "flip":
            # 节点改报：成功之后又装回了旧版（fleet 允许 succeeded → rolled_back），仍在线
            job["status"], job["reason_code"] = "rolled_back", "confirm_timeout"
            s["binary_sha256"], s["agent_version"] = "0" * 64, "v8"
        if job and job["status"] == "sent" and st["gets"] > st.get("sent_at_get", 0):
            o = sc["outcome"][s["id"]]
            o = "succeeded" if o == "flip" else o
            job["status"] = o
            if o == "succeeded":
                s["binary_sha256"], s["agent_version"] = "b" * 64, "v9"
                s["upgrade"] = {"available": False, "target_version": "v9", "reason": "up_to_date"}
            s["heartbeat_online"] = sc.get("online_after", {}).get(s["id"], True)
    jsave("state.json", st)
    out(200, {"servers": st["servers"], "total": len(st["servers"])})
if method == "POST" and path == "/servers/upgrade":
    if not hdr.get("idempotency-key"):
        out(400, {"error": {"code": "bad_request", "message": "此接口要求有效的 Idempotency-Key 请求头"}})
    ids = json.loads(cfg["data-binary"])["server_ids"]
    event("upgrade " + " ".join(ids))
    st["sent_at_get"] = st.get("gets", 0)
    res = []
    for s in st["servers"]:
        if s["id"] in ids:
            s["last_upgrade"] = {"status": "sent", "target_version": "v9", "reason_code": None, "updated_at": "2026-12-10T10:00:00Z"}
            res.append({"server_id": s["id"], "ok": True, "reason": None})
    jsave("state.json", st)
    out(200, {"target_version": "v9", "results": res})
if method == "POST" and path == "/servers/revert" and "revert" in sc:
    # 经通道退回：revert = ok（节点以旧版连上）/ refuse（面板说退不了）/ apply_failed（节点拒绝）/ timeout（退回后旧版没连上）
    if not hdr.get("idempotency-key"):
        out(400, {"error": {"code": "bad_request", "message": "此接口要求有效的 Idempotency-Key 请求头"}})
    ids = json.loads(cfg["data-binary"])["server_ids"]
    event("revert " + " ".join(ids))
    if sc["revert"] == "refuse":
        out(200, {"target_version": "", "results": [{"server_id": i, "ok": False, "reason": sc.get("reason", "no_revert_support")} for i in ids]})
    for s in st["servers"]:
        if s["id"] in ids:
            if sc["revert"] == "ok":
                s["last_upgrade"] = {"status": "succeeded", "target_version": "v8", "reason_code": None, "updated_at": "2026-12-10T10:00:00Z"}
                s["binary_sha256"], s["agent_version"] = GOOD, "v8"
            elif sc["revert"] == "apply_failed":
                s["last_upgrade"] = {"status": "failed", "target_version": "v8", "reason_code": "apply_failed", "updated_at": "2026-12-10T10:00:00Z"}
            else:
                s["last_upgrade"] = {"status": "rolled_back", "target_version": "v8", "reason_code": "confirm_timeout", "updated_at": "2026-12-10T10:00:00Z"}
    jsave("state.json", st)
    out(200, {"target_version": "", "results": [{"server_id": i, "ok": True, "reason": None} for i in ids]})
out(404, {"error": {"code": "not_found", "message": path}})
PY
printf '#!/bin/sh\necho "scp $*" >>"$FAKE_DIR/events.log"\n' >"$W/bin/scp"
printf '#!/bin/sh\necho "systemctl $*" >>"$FAKE_DIR/events.log"\n' >"$W/bin/systemctl"
chmod 0755 "$W/bin/ssh" "$W/bin/scp" "$W/bin/systemctl"
GOOD="$(printf 'good\n' | sha256sum | cut -c1-64)" BAD="$(printf 'bad\n' | sha256sum | cut -c1-64)"

A=11111111-1111-4111-8111-111111111111 B=22222222-2222-4222-8222-222222222222 C=33333333-3333-4333-8333-333333333333
server() { # <id> <名称> <能不能升的原因，空为能升>：主机器装着坏版（BAD）
  jq -nc --arg id "$1" --arg n "$2" --arg r "$3" --arg sha "$BAD" '{id: $id, name: $n, status: "ready", heartbeat_online: true,
    agent_version: "v9", binary_sha256: $sha, public_ipv4: null, public_ipv6: "2001:db8::1",
    serving_node_count: 2, active_node_count: 2, last_upgrade: null,
    upgrade: (if $r == "" then {available: true, target_version: "v9", reason: null} else {available: false, target_version: "v9", reason: $r} end)}'
}
# setup <场景 json>：三台服务器，C 不在线、不能升（not_connected）
setup() {
  rm -rf "$W/run"; mkdir -p "$W/run"
  jq -n --argjson a "$(server $A s-a '')" --argjson b "$(server $B s-b '')" --argjson c "$(server $C s-c not_connected)" \
    '{servers: [$a, $b, $c]}' >"$W/run/state.json"
  printf '%s' "$1" >"$W/run/scenario.json"
}
run() { # <期望退出码> <用例名> <参数…>：跑一次，退出码不对就红
  local want=$1 name=$2 rc=0; shift 2
  FAKE_DIR="$W/run" PATH="$W/bin:$PATH" AMP_CURRENT_THREAD_ID=T-test-thread PANDORA_NODE_UPGRADE_STATE="$W/run/st" \
    PANDORA_NODE_UPGRADE_POLL=0 PANDORA_NODE_UPGRADE_WAIT=5 \
    PROD_ADMIN_EMAIL=admin@example.test PROD_ADMIN_PASSWORD='pa"ss\word 1' NODE_SSH_PASSWORD=node-pass \
    bash "$NU" "$@" >"$W/run/out" 2>&1 || rc=$?
  if [ "$rc" != "$want" ]; then
    echo "FAIL $name：退出码 $rc，期望 $want"; sed 's/^/    /' "$W/run/out"; FAILED=1; return 1
  fi
  echo "ok   $name"
}
check() { # <用例名> <条件命令…>
  local name=$1; shift
  "$@" || { echo "FAIL $name"; sed 's/^/    /' "$W/run/out"; FAILED=1; }
}
events() { cat "$W/run/events.log" 2>/dev/null || true; }
no_revert() { ! events | grep -q '^revert'; }
logged_out() { events | grep -q '^logout pandora_admin_rt=sid\.0\.'; }

setup "{\"login\": \"2fa\", \"rollback_id\": \"$A\"}"
run 4 "a 两步验证：停下" rollback $A && check "a 没发起退回" no_revert
check "a 输出说清楚" grep -q '两步验证' "$W/run/out"

setup "{\"login\": \"captcha\", \"rollback_id\": \"$A\"}"
run 4 "b 人机验证：停下" rollback $A && check "b 没发起退回" no_revert
check "b 输出说清楚" grep -q '人机验证' "$W/run/out"

setup "{\"rollback_id\": \"$A\"}"
run 0 "k rollback 装回 .prev 并以旧版连上" rollback $A
check "k 上了节点机" grep -qx node-rollback "$W/run/events.log"
check "k 节点口令不在命令行参数里" bash -c '! grep -q node-pass "$0"' "$W/run/argv.log"
check "k 后台口令经配置转义后原样到达" bash -c '! grep -q password-garbled "$0"' "$W/run/events.log"
check "k 后台口令不在任何命令行参数里" bash -c '! grep -q "pa.ss" "$0"' "$W/run/argv.log"
check "k 用完登出" logged_out

setup "{\"rollback_id\": \"$A\", \"machines\": 3}"
run 3 "k 多机服务器只回退了主机器：其余几台交人" rollback $A
check "k 主机器照样回退" grep -qx node-rollback "$W/run/events.log"
check "k 说明另外 2 台要人处理" grep -q '另外 2 台加进来的机器没回退' "$W/run/out"

setup "{\"rollback_id\": \"$A\", \"machines_fail\": true}"
run 3 "k 查不到几台机器：主机器照样回退，结尾交人" rollback $A
check "k 查不到几台时主机器照样回退" grep -qx node-rollback "$W/run/events.log"

setup "{\"rollback_id\": \"$A\", \"node_fail\": true}"
run 3 "k 节点机上没有 .prev：交人" rollback $A
# 经通道退回（计划第 3 步）：逐台机器核对这次的退回任务。都成功不登录节点机；面板一台都没发、主机器被拒时才登录（只管主机器）；
# 主机器已退回而别的机器没退回（没建上任务或被拒）时交人，且不再登录（主机器的 .prev 已是刚换下的新版）
k2() { # <用例名> <期望退出码> <期望登录节点机 yes|no> <场景 json 片段>
  setup "{\"rollback_id\": \"$A\", $4}"
  run "$2" "k2 $1" rollback $A || return 0
  if [ "$3" = yes ]; then check "k2 $1：登录了节点机" grep -qx node-rollback "$W/run/events.log"
  else check "k2 $1：没登录节点机" bash -c "! grep -qx node-rollback '$W/run/events.log'"; fi
}
k2 "三台都经通道退回" 0 no '"revert": "ok", "machines": 3, "revert_rows": ["true|succeeded|-", "false|succeeded|-", "false|succeeded|-"]'
check "k2 发了退回" grep -qx "revert $A" "$W/run/events.log"
k2 "面板说退不了：改上节点机" 0 yes '"revert": "refuse"'
k2 "旧进程仍在：不经 SSH 强退" 3 no '"revert": "refuse", "reason": "draining"'
k2 "自检过期：不经 SSH 强退" 3 no '"revert": "refuse", "reason": "preflight_unknown"'
k2 "副本不符：不经 SSH 强退" 3 no '"revert": "refuse", "reason": "backup_invalid"'
k2 "只有副机退回：不强退主机" 3 no '"revert": "ok", "machines": 2, "revert_rows": ["false|succeeded|-"]'
k2 "主机排空、副机换流：不按失联重启主机" 3 no '"revert": "refuse", "machines": 2, "reason": "not_connected"'
k2 "主机换流、副机已退：不按失联重启主机" 3 no '"revert": "ok", "machines": 2, "revert_rows": ["true|failed|not_connected", "false|succeeded|-"]'
k2 "主机器被拒（没有 .prev 等）：改上节点机" 0 yes '"revert": "apply_failed", "revert_rows": ["true|failed|apply_failed"]'
k2 "退回后旧版没连上：交人" 3 no '"revert": "timeout", "revert_rows": ["true|rolled_back|confirm_timeout"]'
k2 "主机器退回了、另一台没建上任务：交人" 3 no '"revert": "ok", "machines": 2, "revert_rows": ["true|succeeded|-"]'
k2 "主机器退回了、另一台被拒：交人，不把新版装回主机器" 3 no '"revert": "ok", "machines": 2, "revert_rows": ["true|succeeded|-", "false|failed|apply_failed"]'

# k3 退回要有目标、不盲装 .prev（审查 12-12：通道退回成功后 .prev 是换下来的坏版，再退一次被节点拒绝转到节点机，就会把坏版装回去）
node_bin() { cat "$W/run/node/usr/local/bin/pandora-native" 2>/dev/null; }
setup "{\"rollback_id\": \"$A\"}"
jq --arg g "$GOOD" '.servers[0].binary_sha256 = $g' "$W/run/state.json" >"$W/run/s" && mv "$W/run/s" "$W/run/state.json"
run 0 "k3 已经回到目标并在线：再退一次直接算成功" rollback $A
check "k3 没发退回、没登录节点机" bash -c '! grep -q "^revert\|^node-rollback" "$0"' "$W/run/events.log"
setup "{\"rollback_id\": \"$A\", \"revert\": \"apply_failed\", \"revert_rows\": [\"true|failed|apply_failed\"], \"node_cur\": \"good\", \"node_prev\": \"bad\"}"
run 0 "k3 面板还报坏版、节点拒绝再退：节点机上已是目标就不动" rollback $A
check "k3 登录了节点机但没把 .prev（坏版）装回去" bash -c '[ "$(cat "$0")" = good ] && ! grep -q "^systemctl restart" "$1"' "$W/run/node/usr/local/bin/pandora-native" "$W/run/events.log"
setup "{\"rollback_id\": \"$A\", \"revert\": \"refuse\", \"node_prev\": \"other\"}"
run 3 "k3 .prev 不是目标：不装、交人" rollback $A
check "k3 节点机上还是原来那版" bash -c '[ "$(cat "$0")" = bad ] && grep -q "不是要回到的那一版" "$1"' "$W/run/node/usr/local/bin/pandora-native" "$W/run/out"
setup "{\"rollback_id\": \"$A\", \"no_target\": true}"
run 3 "k3 没有退回目标：什么都不做" rollback $A
check "k3 没登录后台、没退回、没上节点机" bash -c '! grep -qs "^login\|^revert\|^node-rollback" "$0"' "$W/run/events.log"
setup "{\"rollback_id\": \"$A\", \"no_target\": true, \"node_prev\": \"other\"}"
run 0 "k3 --to 指定目标" rollback $A --to "$(printf 'other\n' | sha256sum | cut -c1-64)"
check "k3 装上了指定的那一版" bash -c '[ "$(cat "$0")" = other ]' "$W/run/node/usr/local/bin/pandora-native"
run 64 "k3 --to 写错格式" rollback $A --to
setup "{\"rollback_id\": \"$A\"}"
run 3 "k3 --to 是空的：不用缺省目标、什么都不做" rollback $A --to ''
check "k3 空 --to 没退回、没上节点机" bash -c '! grep -qs "^revert\|^node-rollback" "$0"' "$W/run/events.log"
setup "{\"rollback_id\": \"$A\", \"revert\": \"ok\", \"node_prev\": \"other\"}"
run 0 "k3 --to 不是通道会装的那一版：不走通道" rollback $A --to "$(printf 'other\n' | sha256sum | cut -c1-64)"
check "k3 没发通道退回" bash -c '! grep -q "^revert" "$0" && [ "$(cat "$1")" = other ]' "$W/run/events.log" "$W/run/node/usr/local/bin/pandora-native"
setup "{\"rollback_id\": \"$A\", \"no_from_sha\": true}"
run 3 "k3 最近一次升级没记升级前的摘要：不往更早找、什么都不做" rollback $A
check "k3 没退回、没上节点机" bash -c '! grep -qs "^revert\|^node-rollback" "$0"' "$W/run/events.log"
setup "{\"rollback_id\": \"$A\", \"machines\": 2, \"node_cur\": \"good\"}"
jq --arg g "$GOOD" '.servers[0].binary_sha256 = $g' "$W/run/state.json" >"$W/run/s" && mv "$W/run/s" "$W/run/state.json"
run 3 "k3 两台机器的服务器：主机器已是目标不算退完" rollback $A

[ "$FAILED" = 0 ] && echo "node-upgrade_test: 全部通过" || { echo "node-upgrade_test: 有失败"; exit 1; }
