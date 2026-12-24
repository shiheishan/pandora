#!/usr/bin/env bash
# prod-upgrade.sh 的契约用例：假 ssh 把远端命令在本机的假面板机上跑（假 pandora fleet、假 release.env），不连生产。
# 管：status 的面板一半与节点一半（节点一半读 pandora fleet rollout：目标、结论、要人处理的换成名字，只列没到目标的），
# 停发以 3 结束，读不出收敛时照样答面板、以 1 结束；节点计划与 --nodes hold 已删（64）；apply 只认没过期、没执行过的面板计划，
# 生产版本变了退 8、旧的节点计划退 8；面板计划 apply 只调 deploy.sh、不往面板机推别的脚本。
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd -P)"
PU="$HERE/prod-upgrade.sh"
W="$(mktemp -d)"
trap 'rm -rf -- "$W"' EXIT
fail() { printf 'prod-upgrade test: FAIL %s\n' "$*" >&2; [ ! -f "$W/out" ] || tail -n 30 "$W/out" >&2; exit 1; }
SB="$W/sb"
mkdir -p "$W/bin" "$SB/opt/pandora/bin"
A=0190a0b1-0000-7000-8000-00000000000a B=0190a0b1-0000-7000-8000-00000000000b C=0190a0b1-0000-7000-8000-00000000000c
export FAKE="$W" SB PANDORA_PROD_UPGRADE_STATE="$W/plans" AMP_CURRENT_THREAD_ID=T-test PATH="$W/bin:$PATH"

printf 'PANDORA_RELEASE_VERSION=v2\n' >"$SB/opt/pandora/release.env"
# 假 pandora fleet：servers 的 12 列来自 servers.tsv；rollout --porcelain 来自 rollout.env，rollout_rc 在时以它退出
cat >"$SB/opt/pandora/bin/pandora" <<'EOF'
#!/usr/bin/env bash
echo "$*" >>"$FAKE/pandora.log"
case "$*" in
  'fleet servers') cat "$FAKE/servers.tsv" ;;
  'fleet rollout --porcelain') [ ! -f "$FAKE/rollout_rc" ] || exit "$(cat "$FAKE/rollout_rc")"; cat "$FAKE/rollout.env" ;;
  *) echo "fake pandora: $*" >&2; exit 1 ;;
esac
EOF
chmod 0755 "$SB/opt/pandora/bin/pandora"
row() { printf '%s\t%s\t%s\t%s\t2\t2\t%s\tv9\t%s\t%s\t-\t-\n' "$@"; }
{
  row "$A" 台湾家宽 online v9 up_to_date succeeded -
  row "$B" 日本sonet online v8 available failed apply_failed
  row "$C" 华为曼谷 offline v8 not_connected - -
} >"$W/servers.tsv"
rollout() { # <STATE> <ATTENTION>
  printf 'MODE=on\nFOLLOW=true\nTARGET_VERSION=v9\nTARGET_SERIAL=9\nSTATE=%s\nREASON=\nTOTAL=2\nON_TARGET=1\nOPEN=0\nWAITING=1\nATTENTION=%s\n' "$1" "$2" >"$W/rollout.env"
}
# 假 ssh：面板机上的路径换进沙盒
cat >"$W/bin/ssh" <<'EOF'
#!/usr/bin/env bash
while [ "${1:-}" != prod ]; do shift; done; shift
cmd="$*"
echo "$cmd" >>"$FAKE/ssh.log"
NODE_SANDBOX=1 exec bash -c "${cmd//\/opt\/pandora/$SB/opt/pandora}"
EOF
printf '#!/usr/bin/env bash\necho "$*" >>"$FAKE/scp.log"\n' >"$W/bin/scp"
printf '#!/usr/bin/env bash\nexit 0\n' >"$W/bin/systemctl"
printf '#!/usr/bin/env bash\ncase "$*" in "release view"*) echo v2 ;; esac\n' >"$W/bin/gh"
chmod 0755 "$W/bin"/*
run() { local rc=0; bash "$PU" "$@" >"$W/out" 2>&1 || rc=$?; return "$rc"; }
plan_id() { sed -n 's/^计划号：\(p[0-9a-f]*\).*/\1/p' "$W/out"; }

# 1. status：面板版本；节点按收敛的目标列没到目标的（不列已在 v9 的），要人处理的写名字
rollout rolling "$B"
run status || fail "1: status 应正常"
grep -q '面板：生产 v2；最新 Release v2，已是最新' "$W/out" && grep -q '节点收敛：总开关 on，跟随 开，目标 v9（发版序号 9）' "$W/out" \
  && grep -q '就绪 2 台里 1 台已在目标，在途 0，在等 1' "$W/out" && grep -q '要人处理：日本sonet' "$W/out" \
  && grep -q '还没升到 v9 的 2 台' "$W/out" && grep -q '日本sonet（v8）：可升，最近一次升级 failed apply_failed' "$W/out" \
  && grep -q '华为曼谷（v8）：离线' "$W/out" && ! grep -q '台湾家宽（' "$W/out" && grep -q '^结论：正常' "$W/out" || fail "1: status 内容不对"

# 2. 停发：以 3 结束，指向 prod-ops
rollout halted ''
rc=0; run status || rc=$?
[ "$rc" = 3 ] && grep -q '停发' "$W/out" || fail "2: 停发应以 3 结束：$rc"

# 3. 面板没在跑（套接字连不上 4）：面板一半照样答，节点一半写明读不出，以 1 结束
rollout done ''
echo 4 >"$W/rollout_rc"
rc=0; run status || rc=$?
[ "$rc" = 1 ] && grep -q '面板：生产 v2' "$W/out" && grep -q '读不出节点收敛（pandora fleet rollout 退出码 4：面板没在跑' "$W/out" \
  || fail "3: 读不出收敛应照答面板、以 1 结束：$rc"
rm "$W/rollout_rc"

# 4. 节点计划与 --nodes hold 都删了；节点的旧子命令一概不认
for a in "plan nodes all" "plan nodes 台湾" "skip 台湾 --why x" "unskip 台湾" "revert-clear 台湾 --why x" "plan panel v3 --nodes hold"; do
  rc=0; # shellcheck disable=SC2086
  run $a || rc=$?
  [ "$rc" = 64 ] && [ -z "$(plan_id)" ] || fail "4: $a 应退 64：$rc"
done

# 5. apply：生产版本变了退 8；过期拒绝；旧的节点计划退 8；执行过的不能再用
install -d -m 0700 "$W/plans"
printf 'CREATED=%s\nKIND=panel\nFROM=v1\nVERSION=v3\n' "$(date +%s)" >"$W/plans/p1234.env"
rc=0; run apply p1234 || rc=$?; [ "$rc" = 8 ] && grep -q '出计划时生产是 v1' "$W/out" || fail "5: 生产版本变了应退 8：$rc"
rc=0; run apply p1234 || rc=$?; [ "$rc" = 1 ] && grep -q '已经执行过' "$W/out" || fail "5: 执行过的计划不能再用：$rc"
printf 'CREATED=%s\nKIND=panel\n' "$(( $(date +%s) - 8000 ))" >"$W/plans/p5678.env"
rc=0; run apply p5678 || rc=$?; [ "$rc" = 1 ] && grep -q '超过两小时' "$W/out" || fail "5: 过期的计划应拒绝：$rc"
printf 'CREATED=%s\nKIND=nodes-manual\nIDS=%s\n' "$(date +%s)" "$A" >"$W/plans/p9abc.env"
rc=0; run apply p9abc || rc=$?; [ "$rc" = 8 ] && grep -q '节点计划已删' "$W/out" || fail "5: 旧的节点计划应退 8：$rc"

# 6. 面板计划：假标签、发布摘要与 deploy.sh，跑真 plan/apply；apply 只调 deploy.sh，不推脚本、不碰节点
mkdir -p "$W/repo/.agents/skills/"{prod-ops,release}
cp "$PU" "$W/repo/.agents/skills/prod-ops/prod-upgrade.sh"
PU="$W/repo/.agents/skills/prod-ops/prod-upgrade.sh"
printf 'echo 新迁移：无\n' >"${PU%/*}/../release/release.sh"
printf 'echo "$*" >>"$FAKE/panel"\n' >"${PU%/*}/deploy.sh"
# git diff 退 1：pdnd 有改动
printf '#!/bin/sh\ncase "$3" in fetch) ;; rev-parse) echo abcdef ;; diff) exit 1 ;; *) exit 2 ;; esac\n' >"$W/bin/git"
printf '#!/bin/sh\necho "%064d  SHA256SUMS"\n' 1 >"$W/bin/gh"
chmod 0755 "$W/bin/git" "$W/bin/gh"
: >"$W/pandora.log"
run plan panel v3 || fail '6: 应能出面板计划'
grep -q '^之后：节点端有改动：面板换版后，跟随开着时新节点包自动成为目标' "$W/out" || fail '6: 节点端有改动要写明之后由面板收敛'
run apply "$(plan_id)" || fail '6: 面板计划应执行成功'
[ "$(cat "$W/panel")" = 'upgrade v3' ] && [ ! -e "$W/scp.log" ] && [ ! -s "$W/pandora.log" ] \
  || fail "6: apply 只应调 deploy.sh：$(cat "$W/panel")；$(cat "$W/scp.log" 2>/dev/null)"

# 7. 只换前端之后（12-24 生产）：程序停在 v2、前端已热切到 v3w（prod/v3w 记 actual=v2），认领写从 v3w 升到 v4。计划与签认领的
#    handoff 同一判据：diff 按生产版本 v3w、程序 v2 判。只按程序版本判会说先升 v3w，检出在 v4 上，计划有阻塞退 9，拉取每 30 秒失败
cat >"${PU%/*}/../release/release.sh" <<'EOF2'
case $1 in
  production-base) echo v3w ;;
  production-binary-base) echo v2 ;;
  diff) echo "$*" >>"$FAKE/diff.args"; echo 新迁移：无
    [ $# = 4 ] || echo '迁移升级：按顺序先升 v3w（没有新迁移，但 v4 发布包记的恢复程序不是生产 v2 的程序）' ;;
esac
EOF2
printf '#!/bin/sh
case "$3" in fetch) ;; rev-parse) case "$*" in *v3w*) echo bbbbbb ;; *) echo abcdef ;; esac ;; diff) exit 1 ;; *) exit 2 ;; esac\n' >"$W/bin/git"
rc=0; run plan panel v4 || rc=$?
id="$(plan_id)"
[ "$rc" = 0 ] && [ -n "$id" ] && grep -qx FROM=v2 "$W/plans/$id.env" && grep -qx VERSION=v4 "$W/plans/$id.env" \
  && [ "$(cat "$W/diff.args")" = 'diff v3w v4 v2' ] || fail "7: 只换前端之后应按生产版本出 v4 的计划：$rc；$(cat "$W/diff.args" 2>/dev/null)"

printf 'prod-upgrade test: PASS\n'
