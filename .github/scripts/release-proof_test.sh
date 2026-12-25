#!/usr/bin/env bash
set -euo pipefail
export GITHUB_REPOSITORY=example/panel GITHUB_SHA=$(git rev-parse HEAD)
base=$(printf b%.0s {1..40})
export binary=$(printf c%.0s {1..64})
# 要找的凭据：架构-基准-基准提交-实跑的程序摘要
proof=amd64-v1.2.3-$base-$binary
gh() {
  case "$2" in
    */workflows/rollback-compat.yml/runs\?*)
      jq -n --arg sha "$GITHUB_SHA" --arg repo "$GITHUB_REPOSITORY" '
        {workflow_runs:[{id:75,run_attempt:2,path:".github/workflows/rollback-compat.yml",
          head_repository:{full_name:$repo},head_branch:"dev",event:"push",head_sha:$sha,
          status:"completed",conclusion:"success",created_at:"2020-01-01T00:00:00Z"}]}' | jq ".workflow_runs[0] |= ($change)" ;;
    */runs/75/artifacts) jq -n --arg name "rollback-2-$proof" '{artifacts:[{name:$name,expired:false}]}' | jq "${artifacts:-.}" ;;
    *) return 1 ;;
  esac
}
export -f gh
export change=. proof
check() { bash .github/scripts/release-proof.sh "$1" 2>/dev/null; }
check "$proof"
# 已撤掉的 inflight 前缀不再认
inflight='.artifacts[0].name |= sub("^rollback-"; "rollback-inflight-")'
for artifacts in '.artifacts += .artifacts' "$inflight" '.artifacts[0].expired=true' '.artifacts[0].name+="x"'; do
  if export artifacts && check "$proof"; then exit 1; fi
done
unset artifacts
# 少给了摘要的（只有架构、基准、基准提交）一律不认：凭据算在哪个程序上必须对得上
for wrong in "${proof/amd64/arm64}" "${proof/v1/v2}" "${proof/$base/c${base:1}}" "${proof%?}b" "${proof%-*}"; do
  if check "$wrong"; then exit 1; fi
done
for change in '.head_sha="old"' '.head_branch="main"' '.event="pull_request"' '.head_repository.full_name="fork/panel"' '.run_attempt=3' '.conclusion="failure"' '.status="in_progress"'; do
  if check "$proof"; then exit 1; fi
done
# 打完标签后在 dev 头上补跑的那一次（workflow_dispatch，跑的是 dev 上的工作流与代码）同样算数；别的分支上手动跑的不算
change='.event="workflow_dispatch"' check "$proof" || { echo 'FAIL dev 上补跑的回滚验证应当算数'; exit 1; }
if change='.event="workflow_dispatch" | .head_branch="feat/x"' check "$proof"; then echo 'FAIL 别的分支上手动跑的不能算'; exit 1; fi
echo '回滚凭据：来源、提交、架构、版本、摘要和重跑隔离通过'

# 凭据算在哪些提交上：一次运行的提交与标签提交之间改的文件都不触发 Rollback compat 时，它看到的输入就是这一版的全部输入
# （2026-12-19：只改说明的头提交 6 次里 3 次整套重跑）。假 GitHub 读 $W/runs，每行一个运行，新的在前：
#   <id> <第几次> <事件> <提交> <状态> <结论，没有写 -> <多少秒前建的> <交的凭据，没有写 ->
here=$PWD; export W=$(mktemp -d); trap 'rm -rf "$W"' EXIT
git init -q "$W/r"; cd "$W/r"
mkdir -p .github/workflows .github/scripts panel docs
cp "$here/.github/workflows/rollback-compat.yml" .github/workflows/
cp "$here/.github/scripts/release-proof.sh" .github/scripts/
echo a >panel/a.go; git add -A; git -c user.name=t -c user.email=t@t commit -qm code
ran=$(git rev-parse HEAD)
commit() { local g; for g in "$@"; do mkdir -p "$(dirname "$g")"; echo x >>"$g"; done; git add -A; git -c user.name=t -c user.email=t@t commit -qm "$*"; }
gh() {
  local id
  case "$2" in
    */workflows/rollback-compat.yml/runs\?*)
      # 第二次查起换成 $W/runs.next（冒充等的那次运行跑完了）
      echo . >>"$W/polls"
      if [[ -f $W/runs.next && $(wc -l <"$W/polls") -gt 1 ]]; then mv "$W/runs.next" "$W/runs"; fi
      jq -Rn --arg repo "$GITHUB_REPOSITORY" --argjson now "$(date +%s)" '{workflow_runs:[inputs | split(" ") |
        {id:(.[0] | tonumber), run_attempt:(.[1] | tonumber), event:.[2], head_sha:.[3], status:.[4],
         conclusion:(if .[5] == "-" then null else .[5] end), created_at:($now - (.[6] | tonumber) | todate),
         path:".github/workflows/rollback-compat.yml", head_repository:{full_name:$repo}, head_branch:"dev"}]}' <"$W/runs" ;;
    */runs/*/artifacts) id=${2%/artifacts}; id=${id##*/}
      awk -v id="$id" '$1 == id && $8 != "-" {print "rollback-" $2 "-" $8}' "$W/runs" |
        jq -Rn '{artifacts:[inputs | {name:., expired:false}]}' ;;
    *) return 1 ;;
  esac
}
export -f gh
other=amd64-v1.2.2-$base-$binary
reuse() { rm -f "$W/polls"; GITHUB_SHA=${TAGGED:-$(git rev-parse HEAD)} PROOF_POLL_SECONDS=0 bash .github/scripts/release-proof.sh "$proof" 2>/dev/null; }
polls() { wc -l <"$W/polls"; }
echo "75 2 push $ran completed success 600 $proof" >"$W/runs"
commit docs/a.md README.md panel/AGENTS.md .agents/skills/x/SKILL.md .github/workflows/other.yml tools/t.go
reuse || { echo 'FAIL 只改说明的头提交应复用前面提交的凭据'; exit 1; }
for f in panel/b.go panel/notes.md panel/tests/e2e.sh .agents/skills/release/release.sh .github/scripts/release-proof.sh \
  .github/scripts/release-rollback.sh .github/workflows/rollback-compat.yml; do
  git reset -q --hard "$ran"; commit docs/a.md; commit "$f"; commit docs/b.md
  if reuse; then echo "FAIL 中间改了会触发的 $f 不能复用"; exit 1; fi
done
# 文件名带非 ASCII 字符、引号、换行的按原名判：git 缺省把这种名字加引号、转义后再打印，带着引号的名字对不上任何一条
# 排除规则（现在的规则以 ** 开头，于是一律算会触发；规则换个写法就可能反过来一律算不触发）
for f in panel/中文.go 'panel/a"b.go' $'panel/a\nb.go'; do
  git reset -q --hard "$ran"; commit docs/a.md; commit "$f"; commit docs/b.md
  if reuse; then echo "FAIL 中间改了会触发的 ${f@Q} 不能复用"; exit 1; fi
done
git reset -q --hard "$ran"; commit docs/说明.md 'docs/a"b.md' $'docs/a\nb.md'
reuse || { echo 'FAIL 只改了名字带中文、引号、换行的说明，应复用前面提交的凭据'; exit 1; }
# 中间有一次没过的运行：不越过它去用更早的成功运行
git reset -q --hard "$ran"; commit docs/a.md; failed=$(git rev-parse HEAD); commit docs/b.md
printf '%s\n' "76 1 push $failed completed failure 300 -" "75 2 push $ran completed success 600 $proof" >"$W/runs"
if reuse; then echo 'FAIL 中间有没过的运行时不能复用更早的'; exit 1; fi
# 不算数的运行（这里是 PR 上的）没过，不挡着用 dev 上成功的那次：先按来源筛，再看过没过
printf '%s\n' "76 1 pull_request $failed completed failure 300 -" "75 2 push $ran completed success 600 $proof" >"$W/runs"
reuse || { echo 'FAIL PR 上没过的运行不该挡着复用 dev 上的凭据'; exit 1; }
echo '回滚凭据：只改说明的头提交沿用最近一次检查，中间改了会触发的文件不沿用'

# 打完标签后补跑的那一次（release.sh ship 打印 preverify dev，auto-release.yml 的 preverify job 派发）。12-25 00:44Z 到
# 01:42Z 连发 7 版，5 版的凭据对着的是推送那一刻在路上的版本，等它出包时生产已多走一版，凭据命不中，各重跑 4 分钟多。
# 补跑的验的是 dev 头，标签打在它之前最后一个改了发布输入的提交上（release.sh tag_commit）：补跑的提交在标签提交之后、
# 中间只隔着说明，照样算数；隔着会触发的文件就不算
git reset -q --hard "$ran"; commit docs/a.md; later=$(git rev-parse HEAD)
printf '%s\n' "77 1 workflow_dispatch $later completed success 100 $proof" "75 2 push $ran completed success 600 $other" >"$W/runs"
TAGGED=$ran reuse || { echo 'FAIL 标签提交之后、只隔着说明的 dev 头上补跑的凭据应当算数'; exit 1; }
commit panel/tests/e2e.sh; later=$(git rev-parse HEAD)
printf '%s\n' "77 1 workflow_dispatch $later completed success 100 $proof" "75 2 push $ran completed success 600 $other" >"$W/runs"
if TAGGED=$ran reuse; then echo 'FAIL 补跑的提交比标签提交多改了会触发的文件，不能算'; exit 1; fi
# 同一个提交上有两次运行（推送时对着旧基准、补跑时对着新基准）：按凭据名找，不只看最新的一次
git reset -q --hard "$ran"
printf '%s\n' "78 1 workflow_dispatch $ran completed success 100 $proof" "75 2 push $ran completed success 600 $other" >"$W/runs"
reuse || { echo 'FAIL 同一提交上补跑的那次交了这份凭据，应当复用'; exit 1; }
printf '%s\n' "78 1 workflow_dispatch $ran completed success 100 $other" "75 2 push $ran completed success 600 $proof" >"$W/runs"
reuse || { echo 'FAIL 同一提交上推送那次交了这份凭据，应当复用'; exit 1; }
printf '%s\n' "78 1 workflow_dispatch $ran completed success 100 $other" "75 2 push $ran completed success 600 $other" >"$W/runs"
if reuse; then echo 'FAIL 两次运行都没交这份凭据，不能复用'; exit 1; fi
# 补跑的那次还没跑完：它已经跑了一半以上（3 到 7 分钟）就等它，不另起一遍；跑完交了这份凭据就复用
echo "79 1 workflow_dispatch $ran in_progress - 300 -" >"$W/runs"
echo "79 1 workflow_dispatch $ran completed success 320 $proof" >"$W/runs.next"
reuse && [[ $(polls) == 2 ]] || { echo "FAIL 补跑的那次快跑完了应当等它（查了 $(polls) 次）"; exit 1; }
# 等到它跑完却没交这份凭据（对着别的基准）、或没过：不复用
echo "79 1 workflow_dispatch $ran in_progress - 300 -" >"$W/runs"
echo "79 1 workflow_dispatch $ran completed success 320 $other" >"$W/runs.next"
if reuse; then echo 'FAIL 等到的运行没交这份凭据，不能复用'; exit 1; fi
[[ $(polls) == 2 ]]
echo "79 1 workflow_dispatch $ran in_progress - 300 -" >"$W/runs"
echo "79 1 workflow_dispatch $ran completed failure 320 -" >"$W/runs.next"
if reuse; then echo 'FAIL 等到的运行没过，不能复用'; exit 1; fi
# 同一个 dev 头先后补跑两次（连着打了两个标签）时，前一次被后一次取消：被取消的不挡着等后一次
printf '%s\n' "80 1 workflow_dispatch $ran in_progress - 300 -" "79 1 workflow_dispatch $ran completed cancelled 400 -" >"$W/runs"
printf '%s\n' "80 1 workflow_dispatch $ran completed success 320 $proof" "79 1 workflow_dispatch $ran completed cancelled 420 -" >"$W/runs.next"
reuse && [[ $(polls) == 2 ]] || { echo "FAIL 前一次补跑被取消时应当等后一次（查了 $(polls) 次）"; exit 1; }
rm -f "$W/runs.next"
# 等的那次一直不跑完：轮数用完就不等了，回去原地验证。循环一定会结束，不取决于查回来什么（这里的假 GitHub 每次都说
# 「300 秒前建的」，只按时间判就永远在等的窗口里）。窗口 20 秒、不睡：第一次查之后最多再查 20 轮
echo "79 1 workflow_dispatch $ran in_progress - 300 -" >"$W/runs"
if PROOF_WAIT_FROM_SECONDS=290 PROOF_WAIT_UNTIL_SECONDS=310 reuse; then echo 'FAIL 一直没跑完的补跑不能复用'; exit 1; fi
[[ $(polls) == 21 ]] || { echo "FAIL 等的轮数应当有上限（查了 $(polls) 次）"; exit 1; }
# 不等的三种：刚开跑的（等它比原地验证还慢）、跑了太久的（多半卡住了）、推送触发的（验的是推送那一刻的基准）
for row in "79 1 workflow_dispatch $ran in_progress - 60 -" "79 1 workflow_dispatch $ran queued - 500 -" "79 1 push $ran in_progress - 300 -"; do
  echo "$row" >"$W/runs"
  if reuse; then echo "FAIL 不该复用：$row"; exit 1; fi
  [[ $(polls) == 1 ]] || { echo "FAIL 不该等：$row（查了 $(polls) 次）"; exit 1; }
done
cd "$here"
echo '回滚凭据：补跑的那次算数，同一提交的几次运行按凭据名找，快跑完的补跑等它'
