#!/usr/bin/env bash
# 只查 GitHub 上的成功凭据，不下载或执行另一次运行的文件。任何未命中由 Release 原地完整验证。
#   release-proof.sh <架构>-<基准>-<基准提交>-<实跑的程序摘要>    找到这份凭据退出 0，没有退出 1
# 凭据是 dev 上一次成功的 Rollback compat 运行交的产物 rollback-<第几次>-<上面那一串>（release-rollback.sh candidate）。
# 认两种运行，都在本仓库的 dev 上、跑的是 dev 上的这份工作流与脚本：
#   推送触发的：验的是推送那一刻的基准（在路上的那一版，没有就是生产在跑的）
#   打完标签后补跑的（workflow_dispatch，release.sh ship 打印 preverify dev 时由 auto-release.yml 派发）：验的是刚打标签的
#   那一版。推送之后、出包之前又发了一版时，推送那次的基准就差了一版（12-25 00:44Z 到 01:42Z 连发 7 版，5 版因此在出包时
#   整套重跑，各 4 分钟多），补跑的这一次正好对上
# PR 与别的分支上的运行不认。
set -euo pipefail
api="repos/$GITHUB_REPOSITORY/actions"
# 按整串凭据名找，一个字符都不能差：少给了摘要的、架构或基准不同的都找不到
want=${1:?}

# 一次运行验的是它那个提交。它与标签提交之间改的每个文件都不会触发这个工作流时，那次运行看到的输入就是这一版的全部输入，
# 凭据照样算数：标签提交只改了说明、skill、别的 CI 而 dev 上没有它的运行（2026-12-19：只改说明的头提交 6 次里 3 次因此
# 整套重跑）；或补跑的是 dev 头，标签打在它之前最后一个改了发布输入的提交上（release.sh tag_commit）。
# 触发规则直接读 rollback-compat.yml 的 push 路径过滤，按 GitHub 的写法判：后面的条目覆盖前面的，! 是排除，* 不跨目录，
# ** 跨。规则里出现认不得的字符就当会触发，不复用
mapfile -t rules < <(sed -n '/^  push:/,/^  pull_request:/p' .github/workflows/rollback-compat.yml | sed -n 's/^      - "\(.*\)"$/\1/p')
(( ${#rules[@]} > 0 ))
glob_regex() {
  local g=$1 r="" i
  [[ $g =~ ^[A-Za-z0-9/._*-]+$ ]] || return 1
  for ((i = 0; i < ${#g}; i++)); do
    if [[ ${g:i:3} == '**/' ]]; then r+='(.*/)?'; ((i += 2))
    elif [[ ${g:i:2} == '**' ]]; then r+='.*'; ((i += 1))
    elif [[ ${g:i:1} == '*' ]]; then r+='[^/]*'
    elif [[ ${g:i:1} == . ]]; then r+='\.'
    else r+=${g:i:1}; fi
  done
  printf '^%s$' "$r"
}
# 规则只换算一次：下面要对几十个提交各比一遍
regexes=()
for rule in "${rules[@]}"; do
  regexes+=("$(glob_regex "${rule#!}" || true)")
done
triggers() { # <文件>：会触发就返回 0
  local f=$1 i hit=1
  for i in "${!rules[@]}"; do
    [[ -n ${regexes[i]} ]] || return 0
    if [[ $f =~ ${regexes[i]} ]]; then
      if [[ ${rules[i]} == '!'* ]]; then hit=1; else hit=0; fi
    fi
  done
  return "$hit"
}
declare -A same=()
# 改了哪些文件按 NUL 分隔读（-z）：名字带非 ASCII 字符、引号、换行时 git 缺省加引号转义后再打印，那样的名字对不上规则
changed=$(mktemp)
trap 'rm -f -- "$changed"' EXIT
same_inputs() { # <提交>：它与标签提交之间改的文件都不触发。读不到这个提交、比不出来都算不同
  local c=$1 f
  if [[ -z ${same[$c]:-} ]]; then
    same[$c]=no
    if [[ $c =~ ^[0-9a-f]{40}$ ]] && git diff -z --name-only --no-renames "$c" "$GITHUB_SHA" >"$changed" 2>/dev/null; then
      same[$c]=yes
      while IFS= read -r -d '' f; do
        if triggers "$f"; then same[$c]=no; break; fi
      done <"$changed"
    fi
  fi
  [[ ${same[$c]} == yes ]]
}

# 补跑的那次还没跑完时等不等：一次完整验证 4 到 5.5 分钟。它已经跑了 3 分钟以上就等（剩下的比原地重验短），等到它建了
# 7 分钟为止（再不完多半卡住了）；推送触发的不等，它验的是推送那一刻的基准
wait_from=${PROOF_WAIT_FROM_SECONDS:-180} wait_until=${PROOF_WAIT_UNTIL_SECONDS:-420} poll=${PROOF_POLL_SECONDS:-10}
# 最多再查这么多轮（缺省 24 轮、4 分钟）：不管查回来什么，这个循环都会结束
left=$(( (wait_until - wait_from) / (poll > 0 ? poll : 1) ))
while :; do
  runs=$(gh api "$api/workflows/rollback-compat.yml/runs?branch=dev&per_page=100")
  pending=""
  # 新的在前。同一批输入上跑完的运行里遇到一次没过的（含被取消的），就不越过它去用更早的成功运行；
  # 比它新的那次补跑还在跑时照样等：它跑完、过了，就是这批输入上最近的结论
  while read -r id attempt sha event status conclusion created; do
    same_inputs "$sha" || continue
    if [[ $status != completed ]]; then
      if [[ $event == workflow_dispatch && -z $pending ]]; then pending="$id $created"; fi
      continue
    fi
    [[ $conclusion == success ]] || break
    if artifacts=$(gh api "$api/runs/$id/artifacts") &&
       jq -e --arg name "rollback-$attempt-$want" '[.artifacts[] | select(.expired == false and .name == $name)] | length == 1' <<<"$artifacts" >/dev/null; then
      echo "复用 dev 回滚验证：run $id（${sha:0:9}，$event），第 $attempt 次，$want" >&2
      exit 0
    fi
  done < <(jq -r --arg repo "$GITHUB_REPOSITORY" '.workflow_runs[] |
    select(.path == ".github/workflows/rollback-compat.yml" and .head_repository.full_name == $repo and
      .head_branch == "dev" and (.event == "push" or .event == "workflow_dispatch")) |
    "\(.id) \(.run_attempt) \(.head_sha) \(.event) \(.status) \(.conclusion) \(.created_at)"' <<<"$runs")
  [[ -n $pending ]] || exit 1
  age=$(( $(date +%s) - $(date -u -d "${pending#* }" +%s) ))
  (( age >= wait_from && age < wait_until && left-- > 0 )) || exit 1
  echo "dev 上补跑的回滚验证 run ${pending%% *} 还没跑完（已跑 ${age} 秒），等它" >&2
  sleep "$poll"
done
