#!/usr/bin/env bash
# 生产升级的统一入口（xiaobai 12-12 定）：看生产现在是什么版本、哪些节点没升，出面板升级计划、执行、继续。先出计划（只读）：
# 目标版本、范围、风险、阻塞原因，给一个计划号；apply 才动生产，动之前重新核对计划锁定的版本，变了就拒绝（不擅自换版）。
# 面板的执行程序是 deploy.sh（面板机上的 upgrade.sh）。节点不经这里升：面板自己每分钟收敛到目标版本（xiaobai 12-19 定，
# prod-ops「节点在线升级」），这里只读它的现状；改收敛的设置在面板机本机用 pandora fleet rollout。
#
#   prod-upgrade.sh status                              只读：面板生产版本与最新 Release、在跑的面板升级；节点收敛的现状
#                                                       （pandora fleet rollout：总开关、目标、结论、要人处理的），节点端按版本
#                                                       分组，还没到目标的逐台列出与原因
#   prod-upgrade.sh plan panel <vX|latest>              面板升到这一版；带不在事务里的迁移的版本不上线（计划有阻塞，退出码 9；
#                                                       xiaobai 12-12 定：日常升级零人工确认，没有专项验证的就不上，不问用户）
#   prod-upgrade.sh apply <计划号>                       执行计划（两小时内出的）
#   prod-upgrade.sh resume                              继续上次没完成的：面板部署还在跑就跟到结束
#
# 退出码：0 正常；1 出错；2、3、4 照 deploy.sh（面板）；3 也是 status 里节点收敛停发了（照 prod-ops「节点在线升级」查）；
# 8 计划锁定的版本变了，什么都没动：重新出计划；9 计划有阻塞（打印了原因，没出计划号）；64 用法。
#
# 先跑 connect.sh（root）。面板升级照 prod-ops「发布」先把检出切到目标版本的标签。计划存在本 orb 的
# PANDORA_PROD_UPGRADE_STATE（缺省 .amp/in/orb-backup/prod-upgrade/），升级的记录在面板机上（upgrade.sh 的历史），换 orb 不丢。
set -euo pipefail
export LC_ALL=C.UTF-8
here="$(cd "$(dirname "$0")" && pwd -P)"
repo="$(cd "$here/../../.." && pwd -P)"
export SSH_AUTH_SOCK="${SSH_AUTH_SOCK_PROD:-$HOME/.ssh/prod/agent.sock}"
state="${PANDORA_PROD_UPGRADE_STATE:-$repo/.amp/in/orb-backup/prod-upgrade}"
thread_ref="${AMP_CURRENT_THREAD_ID:-}"
[[ "$thread_ref" =~ ^T-[A-Za-z0-9-]+$ ]] || thread_ref=-

say() { printf '%s\n' "$*"; }
die() { printf 'prod-upgrade: %s\n' "$1" >&2; exit "${2:-1}"; }
bj() { TZ=Asia/Shanghai date -d "@$1" '+%m-%d %H:%M'; }

#--- 生产现状：读进全局变量 ---
PANEL_VER='' UNIT=''
# 面板生产版本、在跑的面板升级单元
load_prod() {
  local out
  out="$(ssh prod 'sed -n "s/^PANDORA_RELEASE_VERSION=//p" /opt/pandora/release.env 2>/dev/null | head -n 1
    systemctl list-units --plain --no-legend --state=activating,active "pandora-upgrade-*" 2>/dev/null | sed -n "s/^\(pandora-upgrade-[0-9TZ]*\)\.service.*/\1/p" | tail -n 1')" \
    || die "读不出面板机的现状：先跑 connect.sh"
  PANEL_VER="$(sed -n 1p <<<"$out")"
  UNIT="$(sed -n 2p <<<"$out")"
  [[ "$UNIT" =~ ^pandora-upgrade-[0-9]{8}T[0-9]{6}Z$ ]] || UNIT=''
  [[ "$PANEL_VER" =~ ^v[A-Za-z0-9._-]+$ ]] || PANEL_VER=''
}

# 节点的现状：收敛（pandora fleet rollout --porcelain 的 KEY=VALUE 读进 RO）与全部服务器（pandora fleet servers 的 12 列）。
# 读不出时 NODE_ERR 写原因，不退出：面板那一半照样能回答
declare -A RO=()
SERVERS='' NODE_ERR=''
load_nodes() {
  local out k v rc=0
  RO=()
  out="$(ssh prod /opt/pandora/bin/pandora fleet rollout --porcelain)" || rc=$?
  if [ "$rc" != 0 ]; then
    NODE_ERR="读不出节点收敛（pandora fleet rollout 退出码 $rc$([ "$rc" != 4 ] || echo '：面板没在跑或正在重启，过一两分钟再跑')）"
    return 0
  fi
  while IFS='=' read -r k v; do [ -z "$k" ] || RO[$k]="$v"; done <<<"$out"
  SERVERS="$(ssh prod /opt/pandora/bin/pandora fleet servers)" || rc=$?
  [ "$rc" = 0 ] || NODE_ERR="读不出服务器列表（pandora fleet servers 退出码 $rc）"
}
name_of() { awk -F '\t' -v id="$1" '$1 == id { print $2; f = 1 } END { if (!f) print substr(id, 1, 8) }' <<<"$SERVERS"; }
names_of() { local id out=(); for id in $(tr ',' ' ' <<<"$1"); do out+=("$(name_of "$id")"); done; local IFS='、'; printf '%s' "${out[*]}"; }

#--- 计划文件：KEY=VALUE，逐键读（不 source）---
kv() { [ -f "$1" ] || return 0; awk -v k="$2" 'index($0, k "=") == 1 { v = substr($0, length(k) + 2) } END { print v }' "$1"; }
new_plan() { # KEY=VALUE…：写计划，打印计划号
  local id
  id="p$(date +%m%d%H%M)$(od -An -N2 -tx1 /dev/urandom | tr -d ' \n')"
  install -d -m 0700 "$state"
  printf '%s\n' "CREATED=$(date +%s)" "THREAD=$thread_ref" "$@" >"$state/$id.env"
  printf '%s' "$id"
}

# 计划的版式：标题、目标、范围、之后、风险、阻塞。阻塞非空时不出计划号，退出码 9
RISKS=() BLOCKS=()
print_plan() { # <标题> <目标> <范围> <之后>
  say "== $1 =="
  say "目标版本：$2"
  say "范围：$3"
  [ -z "${4:-}" ] || say "之后：$4"
  if [ ${#RISKS[@]} -gt 0 ]; then say "风险："; printf '  - %s\n' "${RISKS[@]}"; else say "风险：无"; fi
  if [ ${#BLOCKS[@]} -gt 0 ]; then say "阻塞："; printf '  - %s\n' "${BLOCKS[@]}"; else say "阻塞：无"; fi
}
finish_plan() { # KEY=VALUE…
  local id
  if [ ${#BLOCKS[@]} -gt 0 ]; then say "结论：有阻塞，没出计划号；处理完再出一次计划"; exit 9; fi
  id="$(new_plan "$@")"
  say "计划号：$id（两小时内有效）"
  say "结论：照上面的计划跑 prod-upgrade.sh apply $id"
}

#--- status ---
latest_release() { gh release view --json tagName -q .tagName 2>/dev/null || true; }

state_text() {
  case "$1" in
    idle) echo '不动（总开关关着或没有目标）' ;;
    rolling) echo '在发' ;;
    soaking) echo '等已升的机器稳定后放开下一批' ;;
    halted) echo '停发（有证据指向这个版本有问题）' ;;
    done) echo '在线的机器都到目标了' ;;
    blocked) echo '整体暂缓' ;;
    *) echo "$1" ;;
  esac
}

# 节点收敛的摘要，节点端按版本分组，还没到目标的逐台列出（名字、版本、在线、能不能升、最近一次升级）
print_nodes() {
  local tv="${RO[TARGET_VERSION]:-}"
  say "节点收敛：总开关 ${RO[MODE]:-?}，跟随 $([ "${RO[FOLLOW]:-}" = true ] && echo 开 || echo 关)，目标 ${tv:-没有}${RO[TARGET_SERIAL]:+（发版序号 ${RO[TARGET_SERIAL]}）}"
  say "  结论：$(state_text "${RO[STATE]:-?}")${RO[REASON]:+（${RO[REASON]}）}；就绪 ${RO[TOTAL]:-?} 台里 ${RO[ON_TARGET]:-?} 台已在目标，在途 ${RO[OPEN]:-?}，在等 ${RO[WAITING]:-?}"
  [ -z "${RO[ATTENTION]:-}" ] || say "  要人处理：$(names_of "${RO[ATTENTION]}")（逐台原因：面板机上 pandora fleet rollout）"
  say "  按服务器（版本是主机器的；收敛的台数按机器算）："
  awk -F '\t' '{ c[$4]++ } END { for (v in c) printf "  %s：%d 台\n", v, c[v] }' <<<"$SERVERS" | sort
  [ -n "$tv" ] || return 0
  awk -F '\t' -v v="$tv" '
    $4 != v {
      why = ($3 == "offline" ? "离线" : ($7 == "available" ? "可升" : $7))
      if ($9 != "-" && $9 != "succeeded") why = why "，最近一次升级 " $9 ($10 == "-" ? "" : " " $10)
      line[++k] = sprintf("  %s（%s）：%s", $2, $4, why)
    }
    END { if (k) { printf "还没升到 %s 的 %d 台：\n", v, k; for (i = 1; i <= k; i++) print line[i] } else print "全部服务器都已是 " v }' <<<"$SERVERS"
}

cmd_status() {
  local latest
  load_prod; load_nodes
  latest="$(latest_release)"
  say "面板：生产 ${PANEL_VER:-读不出}；最新 Release ${latest:-读不到（gh 没登录？）}$([ -z "$latest" ] || [ "$latest" != "$PANEL_VER" ] || echo '，已是最新')"
  [ -z "$UNIT" ] || say "面板升级在跑：$UNIT（resume 跟到结束）"
  if [ -n "$NODE_ERR" ]; then say "节点：$NODE_ERR"; say "结论：节点的现状没读到"; exit 1; fi
  print_nodes
  if [ "${RO[STATE]:-}" = halted ]; then say '结论：节点收敛停发了，照 prod-ops「节点在线升级」查'; exit 3; fi
  say "结论：正常"
}

# 控制接口版本：本检出 deploy.sh 的 CONTROL_API（计划记下，apply 前与面板机持锁后各核一次）
control_api() { sed -n 's/^CONTROL_API=\([0-9][0-9]*\)$/\1/p' "$here/deploy.sh" | head -n 1; }

#--- plan panel ---
RELEASE_SH="$repo/.agents/skills/release/release.sh"
# 发布包的指纹：面板机那个架构的包内 SHA256SUMS 的 sha256，即 Release 附件 <包>.manifest.sha256 里的那个值
# （get.sh 照它核解好的目录，upgrade.sh 的 expect_plan 持锁后再核）；读不到为空
panel_arch() { case "$(ssh prod uname -m)" in x86_64) echo amd64 ;; aarch64 | arm64) echo arm64 ;; *) echo unknown ;; esac; }
sums_digest() { # <版本> <架构>
  gh release download "$1" -p "pandora-panel_${1}_linux_${2}.tar.gz.manifest.sha256" -O - 2>/dev/null \
    | awk 'NR == 1 && $1 ~ /^[0-9a-f]{64}$/ && $2 == "SHA256SUMS" { print $1 }' || true
}

plan_panel() {
  local want="${1:-}" target tag_commit diff verdict mode sums arch after
  [ -n "$want" ] || die "plan panel <vX|latest>" 64
  [ $# = 1 ] || die "plan panel <vX|latest>（--nodes hold 已删：面板升级不碰节点，要停节点放量在面板机上 pandora fleet rollout set --mode off）" 64
  load_prod
  git -C "$repo" fetch -q origin --tags 2>/dev/null || die "git fetch 标签失败"
  if [ "$want" = latest ]; then
    want="$(latest_release)"; [ -n "$want" ] || die "读不到最新 Release（gh 登录了吗）"
  fi
  [[ "$want" =~ ^v[0-9][A-Za-z0-9._-]*$ ]] || die "版本号不合规：$want" 64
  [ -n "$PANEL_VER" ] || die "读不出生产现在的面板版本（/opt/pandora/release.env）"
  if [ "$want" = "$PANEL_VER" ]; then say "生产已经是 $want，不用升"; say "结论：没有要做的"; exit 0; fi
  target="$want"
  # 只换过前端（prod/ 的说明里 actual= 正是面板机上的程序）：按生产版本判、拿程序版本比礼品卡闸，与签认领的 handoff 同一判据。
  # 只按程序版本判会让「先升」指向已经热切上去的那一版，与认领对不上、检出也不在它上面，计划有阻塞（12-24 拉取每 30 秒退 9）
  local old="$PANEL_VER" logical prog=()
  logical="$(cd "$repo" && bash "$RELEASE_SH" production-base 2>/dev/null)" || logical=""
  if [ -n "$logical" ] && [ "$logical" != "$PANEL_VER" ] && [ "$logical" != "$want" ] &&
     [ "$(cd "$repo" && bash "$RELEASE_SH" production-binary-base 2>/dev/null)" = "$PANEL_VER" ]; then
    old="$logical" prog=("$PANEL_VER")
  fi
  diff="$(bash "$RELEASE_SH" diff "$old" "$target" "${prog[@]}" 2>&1)" || die "出不了 $old → $target 的摘要：$(tail -n 3 <<<"$diff")"
  verdict="$(grep '^迁移升级：' <<<"$diff" | tail -n 1 || true)"
  # 生产跳过了版本时按顺序先升紧挨着生产的那一版（release skill「迁移升级」），这一份计划只管这一步
  if [[ "$verdict" == 迁移升级：按顺序先升\ * ]]; then
    target="${verdict#迁移升级：按顺序先升 }"; target="${target%%（*}"
    RISKS+=("生产跳过了版本：这一步先升 $target，升完再对 $want 出计划（逐版升，出事尽量只换程序回滚）")
    diff="$(bash "$RELEASE_SH" diff "$old" "$target" "${prog[@]}" 2>&1)" || die "出不了 $old → $target 的摘要"
    verdict="$(grep '^迁移升级：' <<<"$diff" | tail -n 1 || true)"
  fi
  tag_commit="$(git -C "$repo" rev-parse --verify -q "refs/tags/$target^{commit}")" || die "本检出没有标签 $target"
  arch="$(panel_arch)"
  sums="$(sums_digest "$target" "$arch")"
  [ -n "$sums" ] || BLOCKS+=("读不到 $target 的 $arch 发布包摘要（Release 附件 .manifest.sha256；Release 还没建成？）")
  [ "$(git -C "$repo" rev-parse HEAD)" = "$tag_commit" ] \
    || BLOCKS+=("检出不在 $target：先 git fetch -q origin --tags && git checkout -q --detach $target（prod-ops「发布」），再出计划")
  if grep -q '^生产：走 deploy.sh install' <<<"$diff"; then mode=install; else mode=upgrade; fi
  [[ "$verdict" != 迁移升级：不上线* ]] || BLOCKS+=("${verdict#迁移升级：}")
  [ -z "$UNIT" ] || BLOCKS+=("面板升级 $UNIT 还在跑：等它结束（resume 跟着）")
  after='面板升级不碰节点，只把节点包带到面板机上'
  git -C "$repo" diff --quiet "refs/tags/$PANEL_VER" "refs/tags/$target" -- pdnd nodeapi ':(exclude)pdnd/tests' ':(exclude,glob)**/*_test.go' ':(exclude,glob)**/*.md' 2>/dev/null \
    || after='节点端有改动：面板换版后，跟随开着时新节点包自动成为目标，由面板按试点、放量收敛（status 看进度）'
  # 没有新迁移时 diff 只有「新迁移：无」一行，下面的 grep 匹配不到：set -euo pipefail 下要兜住，否则 plan 静默退 1
  local mig
  mig="$( { grep '^新迁移' <<<"$diff" || true; } | head -n 1)$( { grep -A20 '^新迁移：$' <<<"$diff" || true; } | sed -n 's/^  - /；/p' | tr -d '\n')"
  [ -z "$mig" ] || RISKS+=("$mig")
  [ -z "$verdict" ] || RISKS+=("${verdict}")
  [ "$mode" = upgrade ] || RISKS+=("走 install（改了单元、nginx 或 geoip）：出事自动装回上一版")
  print_plan "面板升级" "$target（$arch 包 ${sums:0:12}，标签提交 ${tag_commit:0:12}）" \
    "面板 $PANEL_VER → $target（deploy.sh $mode，先加密备份，核对就绪，启动失败自动回滚）" "$after"
  finish_plan KIND=panel "FROM=$PANEL_VER" "VERSION=$target" "COMMIT=$tag_commit" "SUMS=$sums" "API=$(control_api)" "ARCH=$arch" "MODE=$mode"
}

#--- apply ---
# changed <为什么>：计划锁定的东西变了，什么都没动
changed() { say "计划锁定的版本变了：$1。什么都没动：重新出计划"; exit 8; }

apply_panel() {
  local p=$1 v mode rc=0 sums
  v="$(kv "$p" VERSION)" mode="$(kv "$p" MODE)"
  load_prod
  [ "$PANEL_VER" = "$(kv "$p" FROM)" ] || changed "出计划时生产是 $(kv "$p" FROM)，现在是 ${PANEL_VER:-读不出}"
  [ "$(git -C "$repo" rev-parse --verify -q "refs/tags/$v^{commit}")" = "$(kv "$p" COMMIT)" ] || changed "标签 $v 指向的提交变了"
  [ "$(git -C "$repo" rev-parse HEAD)" = "$(kv "$p" COMMIT)" ] || die "检出不在 $v：git checkout -q --detach $v 再 apply"
  sums="$(sums_digest "$v" "$(kv "$p" ARCH)")"
  [ -z "$(kv "$p" API)" ] || [ "$(kv "$p" API)" = "$(control_api)" ] || changed "控制接口版本变了（出计划时 $(kv "$p" API)，现在的检出是 $(control_api)）"
  [ "$sums" = "$(kv "$p" SUMS)" ] || changed "$v 的发布包摘要变了（${sums:-读不到}，计划里是 $(kv "$p" SUMS | cut -c1-12)）"
  say "面板：deploy.sh $mode $v"
  # 交给面板机的只有计划定的：别的 PANDORA_UPGRADE_*（另给发布目录、硬升等）一律不带。
  # 生产版本与发布包摘要由面板机持锁后再核（upgrade.sh 的 expect_plan），对不上退出码 8
  local e
  for e in $(compgen -e | grep '^PANDORA_UPGRADE_' || true); do unset "$e"; done
  unset PANDORA_MIGRATIONS_VERIFIED # 跳过迁移对账没有放行入口
  if [[ ${PANDORA_PANEL_PULL:-} == 1 ]]; then
    export PANDORA_UPGRADE_SIGNED_PULL=1
    export PANDORA_UPGRADE_PREV_SUMS="${PANDORA_PANEL_PREV_SUMS:-}"
  fi
  PANDORA_UPGRADE_EXPECT_FROM="$(kv "$p" FROM)" PANDORA_UPGRADE_EXPECT_SUMS="$(kv "$p" SUMS)" \
    bash "$here/deploy.sh" "$mode" "$v" || rc=$?
  case "$rc" in
    0) say "结论：面板已升到 $v，服务已就绪" ;;
    2) say "结论：面板出事、已自动回滚（deploy.sh 退出码 2），照 prod-ops「发布后复查」处理" ;;
    3) say "结论：要处理（deploy.sh 退出码 3），照 prod-ops「发布后复查」" ;;
    4) say "结论：忙（别的变更在进行，或上一次变更没做完、面板机已自己续做），什么都没动：一分钟后再 apply 同一个计划号" ;;
    8) say "结论：面板机持锁核对时，生产版本或发布包与计划锁定的不同：什么都没动，重新出计划" ;;
    *) say "结论：失败（deploy.sh 退出码 $rc）" ;;
  esac
  # 忙时什么都没动，计划还能再用
  [ "$rc" != 4 ] || sed -i '/^APPLIED=/d' "$p"
  exit "$rc"
}

cmd_apply() {
  local id="${1:-}" p
  [[ "$id" =~ ^p[0-9a-f]+$ ]] || die "apply <计划号>" 64
  p="$state/$id.env"
  [ -f "$p" ] || die "本 orb 没有计划 $id（换过 orb 就重新出计划）"
  [ -z "$(kv "$p" APPLIED)" ] || die "计划 $id 已经执行过（$(bj "$(kv "$p" APPLIED)")）：status 看结果，要再做就重新出计划"
  [ $(( $(date +%s) - $(kv "$p" CREATED) )) -lt 7200 ] || die "计划 $id 出了超过两小时，生产可能变了：重新出计划"
  printf 'APPLIED=%s\n' "$(date +%s)" >>"$p"
  case "$(kv "$p" KIND)" in
    panel) apply_panel "$p" ;;
    nodes*) changed '节点计划已删（节点由面板自己收敛，prod-ops「节点在线升级」）' ;;
    *) die "计划 $id 认不出来" ;;
  esac
}

#--- resume ---
cmd_resume() {
  local latest
  load_prod
  if [ -n "$UNIT" ]; then
    say "面板升级 $UNIT 还在跑，跟到结束"
    exec bash "$here/deploy.sh" wait "$UNIT"
  fi
  latest="$(latest_release)"
  if [ -n "$latest" ] && [ "$latest" != "$PANEL_VER" ]; then
    say "面板生产 $PANEL_VER，最新 Release $latest：要升就 prod-upgrade.sh plan panel latest"; exit 0
  fi
  say "结论：没有没完成的面板升级（节点由面板自己收敛，status 看）"
}

case "${1:-}" in
  status) cmd_status ;;
  plan) shift
    case "${1:-}" in
      panel) shift; plan_panel "$@" ;;
      *) die "plan panel <vX|latest>（节点不出计划：面板自己收敛，prod-ops「节点在线升级」）" 64 ;;
    esac ;;
  apply) shift; cmd_apply "$@" ;;
  resume) cmd_resume ;;
  *) awk 'NR > 1 && !/^#/ {exit} NR > 1' "$0" >&2; exit 64 ;;
esac
