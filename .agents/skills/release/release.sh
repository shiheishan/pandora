#!/usr/bin/env bash
# 发版用的三条命令（release skill）：
#
#   release.sh plan [提交]        只读。挑要发的提交：不给就从 dev 最新的推送头往回找第一个能过绿灯闸的
#                                 （与 release.yml 的 preflight 跑同一个 .github/scripts/release-gate.sh，不等没跑完的 run）；
#                                 上个 Release 以来只改了说明、skill、测试、CI 的（NO_RELEASE_PATHS）当没有新东西（退出码 3）；
#                                 算下一个版本号，列出要发的提交、新迁移、生产上走 upgrade 还是 install、守护期哪一档、DB-IP 钉，
#                                 打印一页摘要。最后一行是 `ship <提交> <版本>`，原样交给下一步：<提交> 是 main 要快进到的
#                                 绿头，标签打在它或它之前最后一个改了发布输入、编过候选的提交上（见 tag_commit）。
#                                 一次只有一版在路上（见 in_flight）：上一版还在出包，或已发布、生产还没有结果时退出码 4
#                                 「已排队」；它有结果后再 plan，取那一刻最新的绿提交，期间推的提交并进这一版。
#                                 上线由 handoff 交最新的 Release（见 migration_verdict）。
#                                 不分白天夜里（xiaobai 2026-12-18 定，见下面 NIGHT_QUIET_FROM）。
#   release.sh ship <提交> <版本> 绿灯闸不再重跑：plan 刚跑过，
#                                 签名之前 release.yml 还有一道（发版流水线合并第 1 步，2026-12-19）。推之前再判一次有没有
#                                 版本在路上（有就退出码 4），
#                                 main 快进到这个提交，附注标签打在 tag_commit 给的提交上，再加认领标签 rel-claim/<提交>
#                                 （一次原子推送：同一个提交两路同时 ship 只推得上一路，另一路退出码 4），打印实际推上去的
#                                 标签（从 origin 读）与 release.yml 这次 run 的地址与 id。不签名、不建 Release，那些由
#                                 release.yml 做。
#   release.sh version <提交>     只读。origin 上指向这个提交的 v* 标签（回报版本号一律用它，不抄 plan 算出的号）；它只是不出
#                                 Release 的尾提交时，读它之前最后一个改了发布输入的提交上的；没有退出码 3。
#   release.sh auto               只读。自动发版的开关开着退出码 0，关着 3（见文件末尾 auto 一段）。
#   release.sh quiet              只读。升级有了结果要不要 notify_user（夜里顺利上线不推送，出事照推），打印一行「通知：…」。
#   release.sh handoff            自动发版（auto-release.yml）用：最新的 Release 还没交给升级、没有别的升级在进行、
#                                 打印 `handoff <版本> <提交>`（退出码 0），不推标签，
#                                 由 workflow 签名认领，面板机拉取。不用交 3，等别的升级 4（卡住超过 90 分钟时
#                                 打印「卡住：<版本>」）。
#   release.sh claim <版本> <线程> [--takeover]  升级线程开工第一步：推 prod-claim/<版本>-<n> 认领（退出码 0）；已有人认领 4，
#                                 已有结果标签 3。接手线程带 --takeover 再认领一次；同一线程重复认领同一版幂等成功。
#   release.sh diff <旧版本> <新版本>  只读。两个已发布版本之间的提交、新迁移、生产走 upgrade 还是 install，
#                                 升级生产前的摘要（旧版本取 prod-ops 的 deploy.sh status），最后一行「迁移升级：」说带迁移的版本
#                                 怎么升、生产跳过了带迁移的版本时先升哪一版（见 migration_verdict）
#   release.sh threads <旧版本> <新版本>  只读。两个版本之间的提交现在的跟进线程（登记的 track/ 标签，没有就是 Amp-Thread-ID
#                                 尾注），去重后每行一个线程 ID（T-…），发版流水线升级成功或失败后按它通知（release skill 第 3 节）。
#                                 带 pdnd 时只看改了节点端的提交。
#   release.sh owners <旧> <新> [pdnd]  只读。同一区间逐个提交「<提交前 12 位> <跟进线程>」，改了发布包却没有线程的写 -。
#   release.sh panel-status <提交>  只读：「<状态> <版本>」，缺项 -（见 panel_status）；verify skill「合进 dev 之后」用。
#   release.sh track <提交> <线程> <原因>     补登记跟进线程：推 track/<提交前 12 位>/<线程>（只剩 pr-intake 对账补没有尾注的提交时用）。
#
# 要 gh 已登录（读 Actions、推 main 与标签）、origin 是 GitHub 上的本仓库。
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
repo=""
init_repo() {
  repo="$(gh repo view --json nameWithOwner --jq .nameWithOwner)"
  export GITHUB_REPOSITORY="$repo"
}

die() { echo "release: $*" >&2; exit 1; }
# 没有新东西可发：退出码 3，与出错（1）分开，定时任务据此只回一行
idle() { echo "release: $*" >&2; exit 3; }

# 面板发版与升级不分白天夜里（xiaobai 2026-12-18 定，取代 12-11 的「夜里照常发，三种情况留到 08:00」）：通过检查就出包、
# 交升级、升级，走 install 的也一样。夜里只剩一条：
#   NIGHT_QUIET_FROM 到 NIGHT_UNTIL（北京时间）顺利上线不 notify_user，只在出事时发（quiet 子命令）
NIGHT_QUIET_FROM=$((23 * 60))
NIGHT_UNTIL=$((8 * 60))
# PANDORA_RELEASE_BJ_TIME=HH:MM 只给测试固定钟点
bj_minutes() {
  local hm="${PANDORA_RELEASE_BJ_TIME:-}"
  hm="${hm/:/}"
  [ -n "$hm" ] || hm="$(TZ=Asia/Shanghai date +%H%M)"
  echo $((10#${hm:0:2} * 60 + 10#${hm:2:2}))
}
in_night() { # <开始的分钟数>
  local m
  m="$(bj_minutes)"
  (( m >= $1 || m < NIGHT_UNTIL ))
}

# 改了这些不出 Release：不进发布包、不改线上行为（plan 用）。.github 里出包的 release.yml 另算，改了照样出
NO_RELEASE_PATHS=(
  ':(exclude)docs' ':(exclude).agents' ':(exclude).github' ':(exclude).githooks' ':(exclude).amp'
  ':(exclude)tests' ':(exclude)tools' ':(exclude)panel/tests' ':(exclude)pdnd/tests' ':(exclude)panel/frontend/tests'
  ':(exclude,glob)*.md' ':(exclude,glob)**/AGENTS.md' ':(exclude,glob)**/README.md'
  ':(exclude,glob)**/*_test.go' ':(exclude,glob)**/*_test.sh' ':(exclude,glob)**/*.test.ts' ':(exclude,glob)**/*.test.tsx'
  ':(exclude).gitleaks.toml' ':(exclude).git-blame-ignore-revs' ':(exclude).gitignore'
)
RELEASE_INPUTS=(.github/workflows/release.yml)

fetch() {
  if [ "$(git rev-parse --is-shallow-repository)" = true ]; then git fetch --quiet --unshallow origin; fi
  git fetch --quiet --tags origin '+refs/heads/dev:refs/remotes/origin/dev' '+refs/heads/main:refs/remotes/origin/main'
}

# 跑绿灯闸，不等；过了返回 0，没过把原因写到 stdout。只缺 run（某个该跑的 workflow 没启动）的也放行，打印「发版时补跑：…」：
# 打标签后 release.yml 的绿灯闸在标签上补跑，补不齐不出包
gate() {
  local out
  if out="$(GATE_WAIT_SECONDS=0 GATE_MISSING_OK=1 bash .github/scripts/release-gate.sh "$1" 2>&1)"; then
    grep '^发版时补跑：' <<<"$out" || true
    return 0
  fi
  if grep -q '没跑完' <<<"$out"; then
    echo "CI 还没跑完：$(grep -E 'in_progress|queued' <<<"$out" | awk -F'\t' '{print $2}' | sort -u | paste -sd, -)"
  else
    grep -A3 '::error::' <<<"$out" | sed 's/^::error:://' | head -4
  fi
  return 1
}

# 上一个已发布（非草稿）的 Release 的标签提交
last_release() {
  # 按建立时间取最新：GitHub 列表的顺序不按时间（时间戳版本号 v2026.12.1796703728 排在 v2026.12.17 后面）
  gh api "repos/$repo/releases?per_page=50" --jq '[.[] | select(.draft | not)] | sort_by(.created_at) | last.tag_name'
}

# 下一个版本号：v<年>.<月>.<Unix 秒>
next_version() {
  # 年、月给人看，第三段是此刻的 Unix 秒（仿 Amp 的时间戳版本号）：按语义化版本比较也只往前走，
  # 比原来按当月序号取的 v2026.12.17 之类大，GitHub 的 latest 与任何按版本号比较的地方都不会把新版当成旧版
  date -u +'v%Y.%-m.%s'
}

# 两个提交之间：提交列表、新迁移、生产上走 upgrade 还是 install
summary() {
  local base="$1" sha="$2" count migs install geo
  count="$(git rev-list --count "${base}..${sha}")" || return 1
  migs="$(git diff --name-only --diff-filter=A "${base}" "${sha}" -- ':(glob)panel/db/migrations/*.sql')" || return 1
  migs="$(sed 's#.*/##' <<<"$migs")"
  install="$(git diff --name-only "${base}" "${sha}" -- panel/deploy/systemd panel/deploy/install.sh panel/deploy/install-lib.sh \
    panel/deploy/platform.sh panel/deploy/public-base-url.sh panel/deploy/nginx-pandora.conf panel/deploy/render-nginx.sh \
    panel/deploy/postgresql-pandora.conf panel/deploy/logrotate-pandora)" || return 1
  geo="$(git diff "${base}" "${sha}" -- panel/deploy/build-release.sh | grep -E '^[-+]GEOIP_V[46]_' || true)"
  echo "内容：${count} 个提交"
  git log -n 30 --no-merges --format='  - %s' "${base}..${sha}"
  [ "$count" -le 30 ] || echo "  …（另有 $((count - 30)) 个）"
  if [ -n "$migs" ]; then echo "新迁移："; sed 's/^/  - /' <<<"$migs"; else echo "新迁移：无"; fi
  MIGS="$migs" INSTALL="$install$geo"
  if [ -n "$install$geo" ]; then
    echo "生产：走 deploy.sh install（出事自动装回上一版；启动后检查两次）。原因："
    { [ -z "$install" ] || sed 's/^/  - /' <<<"$install"; [ -z "$geo" ] || echo "  - ip2region 换了钉"; }
  else
    echo "生产：走 deploy.sh upgrade（先加密备份，启动后检查两次，不健康自动回滚）"
  fi
  echo "部署：启动检查通过即完成，后台独立监测"
}

# 带迁移的版本怎么升（用户 2026-12-08 定：出事有自动回滚兜底，不再先问）。迁移只往前走（xiaobai 2027-01-02 定）：upgrade 出事
# 只换回上一版程序、不退迁移，上一版程序跑得了新表结构靠写迁移时守「扩展再收缩」（new-migration skill）。最后一行「迁移升级：」
# 给发起升级的线程与运维线程看：
#   直接升，只换程序回滚   走 upgrade，出事换回生产那一版的程序
#   按顺序先升 <版本>       生产跳过了带迁移的版本（与目标之间还有别的已发布、没失败的 Release）：扩展再收缩只保证紧挨着的
#                           上一版程序跑得了新表结构，先升紧挨着生产的那一个，升完再对下一个出摘要
#   直接升，回滚交运维      走 install：上一版的 install.sh 迁不了新表结构，出事不自动退迁移，把这一版重新装上、交运维
# 没有新迁移时不打印这一行
migration_verdict() {
  local old="$1" new="$2" next
  [ -n "$MIGS" ] || return 0
  next="$(next_release "$old" "$new")"
  if [ -n "$next" ]; then
    echo "迁移升级：按顺序先升 ${next}（生产 ${old} 与 ${new} 之间还有别的 Release，扩展再收缩只保证上一版程序跑得了新表结构；逐版升）"
    return 0
  fi
  if [ -n "$INSTALL" ]; then
    echo "迁移升级：直接升，回滚交运维（走 install：出事不退迁移，把这一版重新装上、交运维）"; return 0
  fi
  echo "迁移升级：直接升，只换程序回滚（迁移只往前走，${old} 的程序跑在新表结构上）"
}

# origin 上指向 <提交> 的 v* 标签（附注标签按它指向的提交算），每行一个
remote_versions() {
  git ls-remote --tags origin 'refs/tags/v*' | awk -v c="$1" '
    $2 ~ /\^\{\}$/ { t = $2; sub(/^refs\/tags\//, "", t); sub(/\^\{\}$/, "", t); if ($1 == c) peeled[t] = 1; else other[t] = 1; next }
    { t = $2; sub(/^refs\/tags\//, "", t); if ($1 == c) light[t] = 1 }
    END { for (t in peeled) print t; for (t in light) if (!(t in other) && !(t in peeled)) print t }' | sort
}

# 生产版本与目标之间、紧挨着生产版本的那个已发布 Release（在两者之间的提交线上，标签提交离生产最近）；没有就空
next_release() {
  local old="$1" new="$2" c t
  while read -r c; do
    for t in $(git tag --points-at "$c" -l 'v*'); do
      [ "$t" != "$new" ] || continue
      # 升级失败、回滚了的版本不再升（打了 prod-failed/），含没修的失败版的也不升：跳过它，按实际生产版本算怎么升
      ! unfixed_failure "$t" "$(git rev-parse "refs/tags/${old}^{commit}")" || continue
      gh release view "$t" -R "$repo" --json isDraft --jq 'select(.isDraft | not) | 1' 2>/dev/null | grep -qx 1 || continue
      printf '%s\n' "$t"; return 0
    done
  done < <(git rev-list --reverse --ancestry-path "refs/tags/${old}..refs/tags/${new}")
}

# GitHub 按 branch 查标签偶尔一直返回空，即使出包已经开始。此时从未过滤的近期运行里精确匹配标签推送。
release_run() {
  local t="$1" fields="$2" select_run="$3" result
  result=$(gh run list -R "$repo" --workflow release.yml --branch "$t" --limit 1 --json "$fields" --jq ".[] | $select_run") || return 1
  if [[ -n $result ]]; then printf '%s\n' "$result"; return; fi
  gh run list -R "$repo" --workflow release.yml --limit 30 --json "headBranch,event,$fields" |
    jq -r --arg tag "$t" "first(.[] | select(.event == \"push\" and .headBranch == \$tag)) | $select_run"
}

# 标签 <版本> 的 release.yml 还在出包：排队或运行中，或推上去 15 分钟内 run 还没起来，返回 0；跑完了（成功就已是
# last_release，失败的照「发错了怎么办」往前修）返回 1；查不到 run 返回 2（不能当成跑完了）
building() {
  local t="$1" st age
  st=$(release_run "$t" status '.status') || return 2
  if [ -n "$st" ]; then
    [ "$st" != completed ]
    return
  fi
  age=$(( $(date +%s) - $(git for-each-ref --format='%(creatordate:unix)' "refs/tags/${t}") ))
  [ "$age" -lt 900 ]
}

# 一次只有一版在路上（xiaobai 2026-12-24 授权照 Amp 的做法重做发版，取代 12-19「不等上一版上线」）：比生产新、没失败的
# v* 标签里有一个还在出包，或最新的 Release 已发布、生产还没有结果（prod/、prod-failed/），就不再打新标签。它有结果后
# 重新 plan，取那一刻最新的绿提交，期间推的提交并进这一版。要出的包数跟着时间走、不跟着推送次数走；生产逐版升、不跳版，
# 出事换回的总是紧挨着的上一版程序（扩展再收缩只保证它跑得了新表结构），handoff 也不会为几个在途的版本逐版等（12-24 12:15Z
# 起 27 分钟打了 13 个版本，排在后面的版本从推送到上线 24 到 87 分钟，不堵时约 10 分钟）。
# 有就打印那一版、返回 0；没有返回 1；查不到（gh、git 出错）打印那一版、返回 2，不能当成没有。
# 还没有 prod/ 标签（没有部署记录）时不排队。出包失败的（跑完了、没有 Release）与不会被交给升级的（unfixed_failure）不算。
# 两条都是 oracle 审查 12-24 指出的：
#   先查出包、后查发布：release.yml 建完 Release 才结束，反过来查的话，上一版在两次查询之间发布完就两头落空，多打一版
#   已发布的只认最新的那个 Release（last_release，与 handoff 同一个）：handoff 只交它（或为它先升中间版），巡检也只盯它；
#   更早的、没人会再交的遗留 Release 算进来会让 plan 永远退出码 4，还没有任何告警。带迁移时 handoff 的「按顺序先升」会先升它
in_flight() {
  local prod prod_c tags t c rc latest live=()
  prod="$(production_base)" || return 2
  [ -n "$prod" ] || return 1
  # 这里在 `|| rc=$?` 的上下文里跑，set -e 不管用：读不到的一律明确返回 2
  prod_c="$(git rev-parse --verify "refs/tags/${prod}^{commit}")" || { echo "$prod"; return 2; }
  tags="$(git tag -l 'v*' --contains "$prod_c" --sort=-v:refname)" || { echo "$prod"; return 2; }
  for t in $tags; do
    # 预发布（带连字符）不会被交接
    [[ $t =~ ^v[0-9][0-9.]*$ ]] || continue
    c="$(git rev-parse --verify "refs/tags/${t}^{commit}")" || { echo "$t"; return 2; }
    [ "$c" != "$prod_c" ] || continue
    ! unfixed_failure "$t" "$prod_c" || continue
    rc=0; building "$t" || rc=$?
    case "$rc" in 0) echo "$t"; return 0 ;; 1) ;; *) echo "$t"; return 2 ;; esac
    live+=("$t")
  done
  [ "${#live[@]}" -gt 0 ] || return 1
  latest="$(last_release)" || { echo "${live[0]}"; return 2; }
  for t in "${live[@]}"; do
    [ "$t" = "$latest" ] || continue
    echo "$t"; return 0
  done
  return 1
}

# plan 与 ship 共用：有版本在路上退出码 4；没有才往下走；别的结果（查不到、出错）一律退出码 1，不能当成没有。
# <排队时接着说的半句> <查不到时接着说的半句>
queue_behind_flight() {
  local flying rc=0
  flying="$(in_flight)" || rc=$?
  case "$rc" in
    0) echo "release: 已排队：${flying} 还在路上（出包中，或已发布、生产还没有结果），$1" >&2; exit 4 ;;
    1) ;;
    *) die "查不到 ${flying:-生产版本之后的标签} 是否还在路上（gh 或 git 出错），$2" ;;
  esac
}

plan() {
  fetch
  queue_behind_flight "它有结果后再 plan，取那时最新的绿提交" "这次不发新版本"
  local base_tag base sha="" why="" c n=0
  base_tag="$(last_release)"
  base="$(git rev-parse --verify "refs/tags/${base_tag}^{commit}")"
  if [ -n "${1:-}" ]; then
    sha="$(git rev-parse --verify "${1}^{commit}")"
    git merge-base --is-ancestor "$sha" origin/dev || die "$sha 不在 origin/dev 上"
    why="$(gate "$sha")" || die "$sha 过不了绿灯闸：$why"
  else
    [ -n "$(git rev-list -1 "${base}..origin/dev")" ] || idle "没有新东西可发：dev 上 ${base_tag} 之后没有新提交"
    # dev 推送的头提交（只有它们被 CI 测过），从新到旧
    local heads
    heads="$(gh api "repos/$repo/actions/runs?branch=dev&event=push&per_page=100" --jq '.workflow_runs[].head_sha' | sort -u)"
    while read -r c; do
      grep -qx "$c" <<<"$heads" || continue
      n=$((n + 1)); [ "$n" -le 5 ] || break
      if why="$(gate "$c")"; then sha="$c"; break; fi
      echo "跳过 ${c:0:9}（$(git log -1 --format=%s "$c")）：$why"
    done < <(git rev-list --first-parent "${base}..origin/dev")
    [ -n "$sha" ] || die "上个 Release ${base_tag} 之后 dev 最近 5 个推送头都过不了绿灯闸，见上面的原因"
  fi
  [ "$sha" != "$base" ] || idle "没有新东西可发：${sha:0:9} 就是 ${base_tag}"
  # 只改了说明、skill、测试、CI、探测站的不出 Release（用户 2026-12-10 定）：发布包与线上行为都不变，
  # 下一个真改动的 Release 会一并带上。发布包里的 panel/deploy/RUNBOOK.md 不算说明
  [ -n "$(git diff --name-only "$base" "$sha" -- . "${NO_RELEASE_PATHS[@]}")" ] \
    || ! git diff --quiet "$base" "$sha" -- "${RELEASE_INPUTS[@]}" \
    || idle "没有新东西可发：${base_tag} 到 ${sha:0:9} 只改了说明、skill、测试或 CI，不出 Release"
  # 已经打过标签：release.yml 还在跑，或失败了。不再打新号，免得每小时给同一个提交发一个标签
  local tagged rc=0
  tagged="$(git tag --points-at "$sha" -l 'v*' | paste -sd' ' -)"
  if [ -n "$tagged" ]; then
    building "${tagged%% *}" || rc=$?
    [ "$rc" != 2 ] || die "查不到 ${tagged} 的 release.yml run（gh 出错），不判是否还在出包"
    if [ "$rc" = 0 ]; then
      echo "release: 已排队：${sha:0:9} 已打标签 ${tagged}，还在出包，之后没有能发的新提交" >&2
      exit 4
    fi
    die "${sha:0:9} 已打过标签 ${tagged}：先看那次 release.yml（gh run list --workflow release.yml），失败了就修好往 dev 推新提交"
  fi
  # 标签也可能打在它之前最后一个改了发布输入的提交上（tag_commit）：那一版还在出包、之后只推了不出 Release 的尾提交时
  # 同样不再打新号。出包失败的分两种：main 已在这个绿头上（那次 ship 推的，之后没有新提交）就和上面一样停下等人修，
  # 不换个号把同一份内容自动重发一遍；之后又推了尾提交（多半是修 CI 的）照旧给它取新号重发
  local rh
  rh="$(release_head "$sha")"
  [ -n "$rh" ] || rh="$sha"
  tagged="$(git tag --points-at "$rh" -l 'v*' | paste -sd' ' -)"
  if [ "$rh" != "$sha" ] && [ -n "$tagged" ]; then
    building "${tagged%% *}" || rc=$?
    [ "$rc" != 2 ] || die "查不到 ${tagged} 的 release.yml run（gh 出错），不判是否还在出包"
    if [ "$rc" = 0 ]; then
      echo "release: 已排队：${rh:0:9} 已打标签 ${tagged}，还在出包，之后没有会出 Release 的新提交" >&2
      exit 4
    fi
    [ "$(git rev-parse origin/main)" != "$sha" ] \
      || die "${rh:0:9} 已打过标签 ${tagged}，之后到 ${sha:0:9} 没有新提交：先看那次 release.yml（gh run list --workflow release.yml），失败了就修好往 dev 推新提交"
  fi
  git merge-base --is-ancestor origin/main "$sha" || die "main 不能快进到 ${sha:0:9}：有人直接往 main 提交过，先把 main 合回 dev"

  local version
  version="$(next_version)"
  # 候选编译时已写入版本。若旧标签占号、时序倒置或查不到候选，按原流程取新号并完整编译。
  # 标签打在哪个提交上（tagc，见 tag_commit）：绿头自己有候选就是它；它只是不出 Release 的尾提交（说明、skill、测试、CI）时，
  # 看它往回最后一个改了发布输入的提交（rh），那个提交编过候选、过了绿灯闸，就用它的候选号、标签打在它身上，出包不重编。
  # main 照样快进到绿头，尾提交里 main 要用的工作流与脚本不落下。指定提交时不换
  local candidate latest tagc="$sha" reused="" tries=("$sha")
  latest=$(git tag -l 'v[0-9]*' --sort=-v:refname | sed -n '1p')
  if [[ -z ${1:-} && $rh != "$sha" ]]; then tries+=("$rh"); fi
  if [[ -f .github/scripts/panel-candidate.sh ]]; then
    for c in "${tries[@]}"; do
      # 是不是推送头、测没测过由下面的候选与绿灯闸管
      [[ $c == "$sha" ]] || tag_before_head_ok "$c" || break
      if candidate=$(GITHUB_REPOSITORY="$repo" bash .github/scripts/panel-candidate.sh "$c" plan) &&
         [[ $candidate != "$latest" ]] && printf '%s\n' "$latest" "$candidate" "$version" | sort -V -C &&
         { [[ $c == "$sha" ]] || why="$(gate "$c")" ||
           { echo "不用 ${c:0:9} 的候选：它自己过不了绿灯闸（${why%%$'\n'*}），标签打在 ${sha:0:9} 上、取新号重编"; false; }; }; then
        tagc=$c
        version=$candidate reused=$candidate
        break
      fi
    done
  fi
  # 取新号（要完整重编）时取最新标签加 1 秒，不取此刻：此刻比之前推的提交的候选号都大，下一版的候选号就不比它大，
  # 又倒置、又取新号，连推时一版接一版都完整重编（12-24 1798115941、1798116106 都是这样）。加 1 秒后之后推的提交照样复用候选。
  # 只认按 next_version 取的时间戳号（年月与秒数对得上）
  local s
  if [[ -z $reused && $latest =~ ^v[0-9]+\.[0-9]+\.([0-9]+)$ ]] && s=$((BASH_REMATCH[1] + 1)) &&
     [[ $(date -u -d "@$((s - 1))" +'v%Y.%-m.%s') == "$latest" ]] && ((s < ${version##*.})); then
    version=$(date -u -d "@$s" +'v%Y.%-m.%s')
  fi
  # ship 照「提交、版本」重算标签提交（tag_commit）。上面没用 rh 的候选（它过不了绿灯闸、指定了提交、刚才没取到）而取的新号
  # 恰好等于它的候选号时，ship 会把标签打到 rh 上：顺延 1 秒。候选号是那次构建的开始时刻，一个提交只有一个，顺延一次就错开
  if [[ -z $reused && $(tag_commit "$sha" "$version" || true) != "$sha" ]]; then
    version=$(date -u -d "@$((${version##*.} + 1))" +'v%Y.%-m.%s')
  fi
  echo
  echo "== 发版计划 =="
  echo "版本：${version}（上一个 Release ${base_tag}）"
  echo "提交：${tagc:0:9} $(git log -1 --format=%s "$tagc")，dev 的 CI 已过绿灯闸"
  [ "$tagc" = "$sha" ] || echo "main：快进到 ${sha:0:9}（标签之后的 $(git rev-list --count "${tagc}..${sha}") 个提交不出 Release）"
  summary "$base" "$tagc"
  local dbip floor
  dbip="$(git show "${tagc}:panel/deploy/update-geoip.sh" | sed -nE "s/^DBIP_MONTH='?([0-9]{4}-[0-9]{2})'?.*/\1/p")"
  floor="$(date -u -d "$(date -u +%Y-%m-01) -1 month" +%Y-%m)"
  if [[ "$dbip" < "$floor" ]]; then
    echo "阻断：DB-IP 钉在 ${dbip}，早于 ${floor}，build-release.sh 会拒绝出包；先换钉（RUNBOOK 第 20 章）"
    exit 1
  fi
  echo
  echo "ship ${sha} ${version}"
}

# 这个提交往回（含它自己）最后一个改了发布输入的提交：NO_RELEASE_PATHS 以外的文件加 RELEASE_INPUTS，与 plan 判
# 「有没有新东西」同一口径。它之后到 <提交> 的都是不出 Release 的尾提交
release_head() { # <提交>
  local a b
  a="$(git rev-list -1 --first-parent "$1" -- . "${NO_RELEASE_PATHS[@]}")"
  b="$(git rev-list -1 --first-parent "$1" -- "${RELEASE_INPUTS[@]}")"
  if [ -n "$a" ] && [ -n "$b" ] && git merge-base --is-ancestor "$a" "$b"; then a="$b"; fi
  echo "${a:-$b}"
}

# 标签能不能打在绿头之前的那个候选提交上。plan 选它、ship 重算标签提交用的是这同一个判断，不会一边排除、另一边又选中
# （oracle 审查 2026-12-25：ship 原来只核候选号，plan 取的新号撞上被排除提交的候选号时，标签被打回那个提交）：
#   它不能在 main 后面：标签提交随版本号只往前走，上一版失败的标签可能打在它之后的尾提交上、main 已跟到那里
#   它不能已打过别的 v* 标签：那是失败的那一版，新号不打回同一个提交
tag_before_head_ok() { # <候选提交> [这一版的版本号：ship 重跑时本地可能已经打上了]
  git merge-base --is-ancestor origin/main "$1" || return 1
  [ -z "$(git tag --points-at "$1" -l 'v*' | grep -vxF -- "${2:-}" || true)" ]
}

# 标签打在哪个提交上（plan 定版本号、ship 打标签，都按「提交、版本」算，结果只取决于这两样）。<提交> 是 main 要快进到的
# 绿头：它自己的 dev 候选号正是 <版本> 就打在它身上；否则看它往回最后一个改了发布输入的提交，标签能打在它身上
# （tag_before_head_ok）、它的候选号又正是 <版本> 时打在那里。打印那个提交、返回 0：出包直接用这份候选（release.yml 的
# compile 按标签提交与版本取），发布包里的程序就是它。都对不上（取了新号、要完整重编）就打在 <提交> 自己身上，返回 1。
# 12-25 连发的 8 版里 5 版的绿头是只改说明或 skill 的尾提交、没编过候选，标签打在它身上，出包各重编 2 到 3 分钟；
# 标签留在候选提交上而不把尾提交留给下一版，是因为 main 上的工作流、新线程读到的 skill 与说明都取自 main
tag_commit() { # <提交> <版本>
  local c rh
  if [ -f .github/scripts/panel-candidate.sh ]; then
    rh="$(release_head "$1")"
    [ "$rh" != "$1" ] || rh=""
    for c in "$1" "$rh"; do
      [ -n "$c" ] || continue
      [ "$c" = "$1" ] || tag_before_head_ok "$c" "$2" || continue
      if GITHUB_REPOSITORY="$repo" bash .github/scripts/panel-candidate.sh "$c" "$2" >/dev/null 2>&1; then echo "$c"; return 0; fi
    done
  fi
  echo "$1"; return 1
}

ship() {
  local sha version tagc
  sha="${1:?用法：release.sh ship <提交> <版本>}"
  version="${2:?用法：release.sh ship <提交> <版本>}"
  [[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || die "版本号不合规：$version"
  fetch
  sha="$(git rev-parse --verify "${sha}^{commit}")"
  git merge-base --is-ancestor "$sha" origin/dev || die "${sha:0:9} 不在 origin/dev 上"
  git merge-base --is-ancestor origin/main "$sha" || die "main 不能快进到 ${sha:0:9}"
  # plan 之后别的发版可能刚推了标签：一次只有一版在路上，推之前再判一次（两路同时过了这里的，由下面的原子推送只放一路）
  queue_behind_flight "不推 ${version}" "不推 ${version}"
  # main 快进到 <提交>，标签打在 tagc 上：两者之间只隔着不出 Release 的尾提交
  tagc="$(tag_commit "$sha" "$version")" || true
  git merge-base --is-ancestor "$tagc" "$sha" || die "标签提交 ${tagc:0:9} 不是 ${sha:0:9} 的祖先"
  local tagged
  tagged="$(git tag --points-at "$tagc" -l 'v*' | grep -vx "$version" | paste -sd' ' - || true)"
  [ -z "$tagged" ] || die "${tagc:0:9} 已打过标签 ${tagged}，不再打 ${version}"
  [ -z "$(git ls-remote --tags origin "refs/tags/${version}")" ] || die "远端已有标签 ${version}：重跑 plan 取新版本号"
  # plan 之后别的发版可能先推了更大的号（plan 取新号是最新标签加 1 秒，比并发推上去的候选号小）：版本号只往前走
  local newest
  newest="$(git tag -l 'v[0-9]*' --sort=-v:refname | grep -vx "$version" | sed -n 1p || true)"
  if [ -n "$newest" ] && ! printf '%s\n' "$newest" "$version" | sort -V -C; then
    echo "release: 已排队：${version} 不比已有的 ${newest} 新，重跑 plan 取新版本号" >&2
    exit 4
  fi
  if git rev-parse -q --verify "refs/tags/${version}" >/dev/null; then
    [ "$(git rev-parse "refs/tags/${version}^{commit}")" = "$tagc" ] || die "本地标签 ${version} 指向别的提交，先 git tag -d ${version}"
  else
    git tag -a "$version" -m "$version" "$tagc"
  fi
  # 一次原子推送：main 快进、v* 标签、认领标签 rel-claim/<提交> 要么都上去，要么都不上去。几路（自动发版、运维线程里手动发版）
  # 同时 ship 时只推得上先到的一路，两个不同名的 v* 标签不会都上去（光靠 --atomic 挡不住：两路的标签名不同、main 都是快进）：
  #   发同一个提交：认领标签同名，后到的建不了；main 已经在这个提交上时 git 把它当成没变、不看租约，所以要认领标签
  #   发不同的提交：--force-with-lease 在这里不是强推（不快进的照样被规则集拒），而是「main 还是我取到的那个才推」
  # 认领标签推上去后不删、不移动；不匹配 v*、prod*、node*，不触发 workflow
  # 认领标签是附注标签、说明里有版本号：两路各建一个不同的标签对象，后到的推不上去（同名、同对象的标签 git 当成没变）
  # 认领标签按 <提交>（main 要到的绿头）记，不按标签提交记：同一个绿头的两路可能把标签落在不同的提交上（一路取到候选、
  # 打在候选提交上，另一路没取到、取新号打在绿头上），按标签提交记两个名字就不同，两个版本都会上去
  local main_before claim="rel-claim/${sha}"
  main_before="$(git rev-parse origin/main)"
  git tag -f -a "$claim" -m "${version} $(hostname 2>/dev/null) $$" "$sha" >/dev/null
  if ! git push --atomic --force-with-lease="refs/heads/main:${main_before}" origin \
    "${sha}:refs/heads/main" "refs/tags/${version}" "refs/tags/${claim}"; then
    git fetch --quiet origin '+refs/heads/main:refs/remotes/origin/main' || true
    if [ "$(git rev-parse origin/main)" != "$main_before" ] || [ -n "$(git ls-remote --tags origin "refs/tags/${claim}")" ]; then
      git tag -d "$version" "$claim" >/dev/null 2>&1 || true
      echo "release: 已排队：别的发版刚把 main 推到 $(git rev-parse --short origin/main)，不推 ${version}" >&2
      exit 4
    fi
    die "推 main 与标签 ${version} 失败（见上），什么都没推上去"
  fi
  # 版本号以 origin 上实际指向这个提交的标签为准（回报、通知都用这一行，不抄 plan 算出的号）
  local pushed
  pushed="$(remote_versions "$tagc" | paste -sd' ' -)"
  [ "$pushed" = "$version" ] || die "推完后 origin 上指向 ${tagc:0:9} 的 v* 标签是「${pushed}」，不是只有 ${version}：先查清再继续"
  if [ "$tagc" = "$sha" ]; then echo "已推 main → ${sha:0:9} 与标签 ${version}"
  else echo "已推 main → ${sha:0:9}，标签 ${version} 打在 ${tagc:0:9}（它之后到 main 的提交不出 Release）"; fi
  echo "version ${version}"
  local i run=""
  for i in $(seq 1 12); do
    run=$(release_run "$version" databaseId,url '"\(.databaseId) \(.url)"' 2>/dev/null || true)
    [ -z "$run" ] || break
    sleep 5
  done
  [ -n "$run" ] || die "main 与标签已推上去，但 60 秒内没看到 release.yml 的 run：不要重跑 ship，用 gh run list --workflow release.yml 看"
  echo "release.yml：${run#* }"
  echo "下一步：gh run watch ${run%% *} --exit-status"
}

# 后台回滚会追加失败标签，原来的成功标签仍在。交接与发布巡检用同一基准。
production_base() {
  git tag -l 'prod/*' 'prod-failed/*' --sort=-v:refname | awk -F/ '
    $1 == "prod-failed" { failed[$2] = 1 }
    $1 == "prod" { versions[++n] = $2 }
    END { for (i = 1; i <= n; i++) if (!(versions[i] in failed)) { print versions[i]; break } }'
}

# <版本> 不会被交给升级：它自己失败了，或含一个比 <生产提交> 新、在它出包之后才失败的版本（失败版之后、修好之前出的包，
# 标签不晚于失败标签）。handoff、排队、认领和先升哪一版共用这一个判定
unfixed_failure() {
  local t="$1" prod_c="$2" c f fc
  c=$(git rev-parse "refs/tags/$t^{commit}")
  for f in $(git tag -l 'prod-failed/*'); do
    fc=$(git rev-parse "refs/tags/$f^{commit}")
    if git merge-base --is-ancestor "$fc" "$c" && ! git merge-base --is-ancestor "$fc" "$prod_c" &&
       (( $(git for-each-ref --format='%(creatordate:unix)' "refs/tags/$t") <= $(git for-each-ref --format='%(creatordate:unix)' "refs/tags/$f") )); then
      return 0
    fi
  done
  [ -n "$(git tag -l "prod-failed/$t")" ]
}

# 把最新的 Release 交给升级（自动发版 auto-release.yml 用，release skill 第 3 节）。状态全在 origin 的标签里：
#   这一版已有 prod/、prod-failed/                         → 3 不用交
#   比生产新的 prod-claim/ 那一版还没有 prod/、prod-failed/ → 4 等它
#   含上一次失败的提交、又比失败标签早推（失败那一版守护期里出的包）→ 打 prod-failed/<版本>「含 <失败版>，没修，跳过」，3
#   「迁移升级」说按顺序先升 <中间版>                       → 交中间版
# 能交就打印摘要与最后一行 `handoff <版本> <提交>`，由 sign.sh 签认领（不推任何标签）
handoff() {
  fetch
  local tag sha start base target out verdict
  tag="$(last_release)"
  [ -n "$tag" ] && [ "$tag" != null ] || die "取不到最新的 Release"
  sha="$(git rev-parse --verify "refs/tags/${tag}^{commit}")"
  [ -z "$(git tag -l "prod/${tag}" "prod-failed/${tag}")" ] || idle "${tag} 已有结果标签，不用交"
  base="$(production_base)"
  [ -n "$base" ] || die "没有 prod/ 标签，不知道生产是哪一版"
  # 比生产新、交出去了（签名认领 prod-claim/<版本>-<n>）还没有 prod/、prod-failed/ 的（按版本号比，不按打标签的先后）：有就等它
  for start in $(git tag -l 'prod-claim/*' | sed -E 's#^prod-claim/##; s#-[0-9]+$##' | sort -urV); do
    [ "$(printf '%s\n%s\n' "$base" "$start" | sort -V | tail -n 1)" = "$start" ] && [ "$start" != "$base" ] || break
    [ -z "$(git tag -l "prod/${start}" "prod-failed/${start}")" ] || continue
    echo "release: ${start} 还在升级（有 prod-claim/、还没有 prod/、prod-failed/），等它" >&2
    exit 4
  done
  [ "$base" != "$tag" ] || idle "${tag} 已在生产"
  # 含没修的失败版（失败版之后、修好之前出的包）：不交，记成失败。冻结撤掉后只靠这一道，不能只看最近一个结果标签
  # （失败之后别的版本又有了 prod/ 时会漏，12-19 审查）
  if unfixed_failure "$tag" "$(git rev-parse "refs/tags/${base}^{commit}")"; then
    git tag -a "prod-failed/${tag}" -m "含没修的失败版，跳过（${HANDOFF_BY:-release.sh handoff}）" "$sha"
    git push --quiet origin "refs/tags/prod-failed/${tag}" || die "推 prod-failed/${tag} 失败"
    idle "${tag} 含升级失败、没修的版本，打了 prod-failed/${tag}，不交"
  fi
  out="$(mktemp)"
  { echo "== 升级生产：${base} → ${tag} =="
    summary "$(git rev-parse --verify "refs/tags/${base}^{commit}")" "$sha"
    migration_verdict "$base" "$tag"; } >"$out"
  verdict="$(tail -n 1 "$out")"
  target="$tag"
  if [[ "$verdict" == 迁移升级：按顺序先升\ * ]]; then target="${verdict#迁移升级：按顺序先升 }"; target="${target%%（*}"; fi
  cat -- "$out"; rm -f -- "$out"
  # 交接记录就是 sign.sh 签的 prod-claim/<版本>-1（不推别的标签）。没签上的下一次
  # 自动发版照常再交一次；同时跑的两次由 auto-release.yml 的 concurrency 排开，sign.sh 推同名认领也只有一个推得上
  echo "handoff ${target} $(git rev-parse "refs/tags/${target}^{commit}")"
}

# 升级有了结果要不要 notify_user：北京时间 23:00 到 08:00 顺利上线不推送（出事照推），打印一行
quiet() {
  if in_night "$NIGHT_QUIET_FROM"; then echo "通知：夜里，顺利上线不 notify_user，只在出事（回滚、交运维、退出码 2、3、复查告警）时发"
  else echo "通知：白天，顺利上线也 notify_user"; fi
}

# 改动的跟进线程：提交的 Amp-Thread-ID 尾注（核验登记精简后只认它，2026-12-19）。2026-12-19 之前登记的附注标签
# track/<提交前 12 位>/<线程> 照读，最后登记的算数；之后只剩 pr-intake 对账补没有尾注的提交时还写（track 子命令）。
TID_RE='T-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}'
# pr-intake 对账只查这以后的提交（这套记法之前的改动按旧做法跟过了）
TRACK_SINCE=1797048000

# <提交全号> → 跟进过它的线程，一行一个，最后一行是现在的跟进线程（尾注在前，登记的按登记时间排在后）
owners_of() {
  git log -1 --format='%(trailers:key=Amp-Thread-ID,valueonly)' "$1" | grep -oE "$TID_RE" | head -n 1 || true
  git for-each-ref --sort=creatordate --format='%(refname:strip=4)' "refs/tags/track/${1:0:12}/" | grep -xE "$TID_RE" || true
}

# 这个提交改了进发布包、会改变线上行为的东西（口径同 plan 的 NO_RELEASE_PATHS）
shipped_paths() {
  local commit="$1"; shift
  git diff-tree --no-commit-id --name-only -r "$commit" -- . "${NO_RELEASE_PATHS[@]}" "$@"
}
ships() { [ -n "$(shipped_paths "$1")" ]; }

# owners <旧> <新> [pdnd]：区间里每个提交一行「<提交前 12 位> <跟进线程>」，新的在前；没有线程又改了发布包的写 -，
# 只改说明、skill、测试、CI 又没有线程的不列
owners() {
  local paths=() c o
  [ "${3:-}" != pdnd ] || paths=(-- pdnd nodeapi ':(exclude)pdnd/tests' ':(exclude,glob)**/*_test.go' ':(exclude,glob)**/*.md')
  for c in $(git rev-list "$(git rev-parse --verify "$1^{commit}")..$(git rev-parse --verify "$2^{commit}")" "${paths[@]}"); do
    o="$(owners_of "$c" | tail -n 1)"
    if [ -n "$o" ]; then echo "${c:0:12} $o"; elif ships "$c"; then echo "${c:0:12} -"; fi
  done
}

# 节点端的改动（口径同节点端发版序号：pdnd nodeapi，去掉测试与说明）
PDND_PATHS=(pdnd nodeapi ':(exclude)pdnd/tests' ':(exclude,glob)**/*_test.go' ':(exclude,glob)**/*.md')

# <提交全号> → 要核的对象，一行一个（panel、pdnd）；读不到就失败（不能当成「什么都没改」）
objects_of() {
  local p d
  p="$(shipped_paths "$1" ':(exclude)pdnd')" || return 1
  d="$(git diff-tree --no-commit-id --name-only -r "$1" -- "${PDND_PATHS[@]}")" || return 1
  [ -z "$p" ] || echo panel
  [ -z "$d" ] || echo pdnd
}

# 推一个只追加的记录标签（已在 origin 上就什么都不做）：<标签> <指向的提交> <说明>
push_record() {
  if [ -z "$(git ls-remote --tags origin "refs/tags/$1")" ]; then
    git rev-parse -q --verify "refs/tags/$1" >/dev/null || git tag -a "$1" -m "$3" "$2"
    git push -q origin "refs/tags/$1"
  fi
}
thread_arg() { printf '%s' "$1" | grep -oE "$TID_RE" | head -n 1 || true; }

# 先在面板机撤销原执行者，再用同一个下一号标签争认领。推送断线可重做，不能让旧计划复活。
retire_claim() {
  local v=$1 owner=$2
  [[ $v =~ ^v[0-9]+(\.[0-9]+)*$ && ( $owner == pull || $owner =~ ^${TID_RE}$ ) ]] || return 1
  SSH_AUTH_SOCK="${SSH_AUTH_SOCK_PROD:-$HOME/.ssh/prod/agent.sock}" ssh prod "bash -s -- $v $owner" <<'REMOTE'
set -euo pipefail
v=$1 owner=$2
cd /var/lib/pandora-upgrade
if [[ -d /var/lib/pandora-panel-pull ]]; then
  exec 8>/var/lib/pandora-panel-pull/lock
  flock -n 8
fi
exec 9>/run/pandora-upgrade.lock
flock -n 9
[[ ! -e journal && ! -e change-in-progress ]]
units=$(systemctl list-units --no-legend --no-pager --plain --state=activating,active,reloading,deactivating 'pandora-upgrade-*.service')
[[ -z $units ]]
cur=$(sed -n 's/^PANDORA_RELEASE_VERSION=//p' /opt/pandora/release.env)
[[ $cur =~ ^v[0-9]+(\.[0-9]+)*$ ]]
field() { sed -n "s/^$1=//p" result; }
[[ -s result ]]
target=$(field to)
status=$(field result)
[[ $(field action) =~ ^(install|upgrade)$ && $(field unit) =~ ^pandora-upgrade-[0-9]{8}T[0-9]{6}Z$ ]]
if [[ $target == "$v" ]]; then
  if [[ $status == ok && $cur == "$v" ]]; then echo completed; exit 0; fi
  [[ $status == refused && $(field from) == "$cur" ]]
else
  [[ $target == "$cur" && $status == ok ]]
  [[ ! -e /var/lib/pandora-panel-pull/$v/pending ]]
fi
[[ $cur != "$v" && $(printf '%s\n' "$cur" "$v" | sort -V | tail -1) == "$v" ]]
install -d -m 0700 retired
touch "retired/$v-$owner"
sync -f retired
echo retired
REMOTE
}

# panel-status <提交>：面板一侧上线到哪了，打印「<状态> <版本>」，缺项 -（核验登记精简后不再带核验结果，2026-12-19）。
#   no-release 不进发布包；node-only 只改节点端；waiting 还没上线（版本是 -）；failed 那一版失败或回滚了；
#   online 含它、没回滚的最新生效版本
panel_status() {
  local c objects tags v state=waiting
  [ $# = 1 ] && [[ $1 =~ ^[0-9a-f]{7,40}$ ]] || die '用法：panel-status <dev 提交 SHA>'
  fetch
  c="$(git rev-parse --verify --end-of-options "$1^{commit}")"
  git merge-base --is-ancestor "$c" origin/dev || die "$1 不在 dev"
  objects="$(objects_of "$c")" || die "读不到 ${c:0:12} 改了什么"
  if [ -z "$objects" ]; then echo 'no-release -'; return; fi
  if [ "$objects" = pdnd ]; then echo 'node-only -'; return; fi
  tags=$(git tag --contains "$c" -l 'prod/*' 'prod-failed/*')
  v=$(awk -F/ '$1=="prod-failed" {bad[$2]=1} $1=="prod" {seen[$2]=1}
    END {for (v in seen) if (!bad[v]) print v}' <<<"$tags" | sort -V | tail -1)
  if [ -n "$v" ]; then echo "online $v"; return; fi
  v=$(awk -F/ 'NF==2 {print $2}' <<<"$tags" | sort -V | tail -1)
  if grep -Fxq "prod-failed/$v" <<<"$tags"; then state=failed; fi
  echo "$state ${v:--}"
}

# quiet 不连 GitHub 也能答
case "${1:-}" in quiet | production-base) ;; *) init_repo ;; esac
case "${1:-}" in
  production-base) production_base ;;
  panel-status) shift; panel_status "$@" ;;
  plan) shift; plan "$@" ;;
  version)
    [ $# -eq 2 ] || die "用法：release.sh version <提交>"
    c="$(git rev-parse --verify "$2^{commit}")"
    v="$(remote_versions "$c")"
    # ship 的 <提交> 是 main 快进到的绿头，标签可能打在它之前最后一个改了发布输入的提交上（tag_commit）
    [ -n "$v" ] || v="$(remote_versions "$(release_head "$c")")"
    [ -n "$v" ] || idle "origin 上没有指向 ${2} 的 v* 标签"
    printf '%s\n' "$v" ;;
  quiet) quiet ;;
  handoff) handoff ;;
  claim)
    # 认领升级这一版（xiaobai 12-12 定：升级状态按版本记在标签里，不靠插件宿主的本地文件）：prod-claim/<版本>-<n>，说明写线程。
    # 升级线程开工第一步认领：已有人认领退出码 4（打印是谁），已有结果 3。接手线程带 --takeover 认领下一号：只有 prod/、
    # prod-failed/ 算完。线程退出由运维核实到具体认领号，拉取任务由面板机上的锁与记录核实。
    [ $# -eq 3 ] || { [ $# -eq 4 ] && [ "$4" = --takeover ]; } || die "用法：release.sh claim <版本> <线程> [--takeover]"
    t="$(thread_arg "$3")"; [ -n "$t" ] || die "线程要写成 T-… 或线程链接"
    fetch
    git rev-parse -q --verify "refs/tags/$2^{commit}" >/dev/null || die "没有标签 $2"
    # 同一线程再认领同一版是幂等的（接手线程先 --takeover，再照常规流程 claim 一次）：已是最后一个认领者就直接成功，
    # 只有终局（prod/、prod-failed/）才停
    last="$(git tag -l "prod-claim/$2-*" --sort=-v:refname | head -n 1)"
    if [ -n "$last" ] && [ "$(git for-each-ref --format='%(contents:subject)' "refs/tags/$last")" = "认领升级：$t" ]; then
      done_tag="$(git tag -l "prod/$2" "prod-failed/$2" | head -n 1)"
      [ -z "$done_tag" ] || idle "$2 已有结果标签 ${done_tag}"
      echo "claim ${last#refs/tags/} $t"; exit 0
    fi
    done_tag="$(git tag -l "prod/$2" "prod-failed/$2" | head -n 1)"
    [ -z "$done_tag" ] || idle "$2 已有结果标签 ${done_tag}"
    # 与 handoff 同一判定：含没修的失败版的包不认领（冻结撤掉后由 prod-failed/ 挡，12-19 审查）
    base="$(production_base)"
    if [ -n "$base" ] && unfixed_failure "$2" "$(git rev-parse "refs/tags/${base}^{commit}")"; then
      idle "$2 含升级失败、没修的版本（prod-failed/），不认领"
    fi
    n=0
    if [[ -n $last ]]; then
      n=${last##*-}
      [[ $n =~ ^[1-9][0-9]{0,8}$ ]] || die "认领序号不合法"
      subject=$(git for-each-ref --format='%(contents:subject)' "refs/tags/$last")
      owner=${subject#认领升级：}
      if [[ $subject == 'panel-pull-v1 '* && $last == "prod-claim/$2-1" ]]; then owner=pull; fi
      if [[ ${4:-} != --takeover || ( $owner != pull && ${PANDORA_STOPPED_CLAIM:-} != "$last" ) ]]; then
        echo "release: $2 已有线程认领：$(git for-each-ref --format='%(contents:subject)' "refs/tags/$last")" >&2; exit 4
      fi
      verdict=$(retire_claim "$2" "$owner") || verdict=unknown
      case $verdict in
        completed) idle "$2 已升级成功，只补结果标签，不重复部署" ;;
        retired) ;;
        *) echo "release: 未确认 $last 可安全接手，查升级单元和续做记录" >&2; exit 4 ;;
      esac
    fi
    c="prod-claim/$2-$((n + 1))"
    git tag -a "$c" -m "认领升级：$t" "refs/tags/$2^{commit}"
    if ! git push -q origin "refs/tags/$c"; then
      git tag -d "$c" >/dev/null 2>&1 || true
      [ -n "$(git ls-remote --tags origin "refs/tags/$c")" ] || die "推不上 ${c}（不是别人抢先，是推送出错）"
      echo "release: 推不上 ${c}：别的线程刚认领了" >&2; exit 4
    fi
    echo "claim $c $t" ;;
  auto)
    # 自动发版开着没有（release skill「自动发版的开关」）：dev 上 .github/auto-release.env 写 AUTO_RELEASE=on，
    # 且 main 上已有 auto-release.yml（workflow_run 与定时只跑默认分支上的那份）。开着退出码 0，关着 3
    fetch
    if git show origin/dev:.github/auto-release.env 2>/dev/null | grep -qx 'AUTO_RELEASE=on' \
      && git cat-file -e origin/main:.github/workflows/auto-release.yml 2>/dev/null; then echo "自动发版：开着（GitHub Actions 发版与交升级）"
    else idle "自动发版：关着（照 release skill「发版运行」）"; fi ;;
  diff)
    [ $# -eq 3 ] || die "用法：release.sh diff <生产当前版本> <要升级到的版本>"
    fetch
    echo "== 升级生产：$2 → $3 =="
    summary "$(git rev-parse --verify "refs/tags/$2^{commit}")" "$(git rev-parse --verify "refs/tags/$3^{commit}")"
    migration_verdict "$2" "$3" ;;
  ship) shift; ship "$@" ;;
  threads)
    # 第 4 个参数 pdnd：只看改了节点端的提交（口径与节点端发版序号相同）
    [ $# -eq 3 ] || { [ $# -eq 4 ] && [ "$4" = pdnd ]; } || die "用法：release.sh threads <旧版本> <新版本> [pdnd]"
    fetch
    owners "refs/tags/$2" "refs/tags/$3" "${4:-}" | awk '$2 != "-" && !seen[$2]++ { print $2 }' ;;
  owners)
    [ $# -eq 3 ] || { [ $# -eq 4 ] && [ "$4" = pdnd ]; } || die "用法：release.sh owners <旧> <新> [pdnd]"
    fetch
    owners "$2" "$3" "${4:-}" ;;
  track)
    [ $# -eq 4 ] || die "用法：release.sh track <提交> <线程> <一句原因>"
    t="$(thread_arg "$3")"; [ -n "$t" ] || die "线程要写成 T-… 或线程链接"
    fetch
    sha="$(git rev-parse --verify "$2^{commit}")"
    git merge-base --is-ancestor "$sha" origin/dev || die "$2 不在 origin/dev 上"
    push_record "track/${sha:0:12}/$t" "$sha" "跟进线程：$t（$4）"
    echo "track ${sha:0:12} $t" ;;
  *) sed -n '2,/^set -euo/p' "$0" >&2; exit 64 ;;
esac
