#!/usr/bin/env bash
set -euo pipefail
# 回滚兼容检查跑在哪个程序上：dev 推送（candidate）与正式发版（release）用同一个预测基准（release.sh predicted-base），
# 凭据按「架构-基准-基准提交」记，后面跟实跑的程序摘要。查询失败不能当成首次部署。
#   candidate：基准已发布就用发布包里的程序（先核来源证明）；基准还在出包或还没打标签（--pending，连续发版时的基准漂移，
#              2026-12-19）就用它的 dev 候选程序。候选没有签名，凭据只记它的摘要。还没打标签的基准只在本机打一个
#              轻量标签给检查用（不推送），版本号是候选构建定的、出包时会打的那个
#   release：  基准必须已发布。核过发布包的来源证明后取程序算摘要，等于凭据里的摘要才复用（候选与发布包是同一个
#              程序时才成立）；对不上、没有凭据就原地完整验证
mode=${1:?用法：release-rollback.sh <candidate|release>}
[[ $mode == candidate || $mode == release ]]
pending=""
if [[ $mode == candidate ]]; then pending=--pending; fi
# 连推时先等前一版，等到了基准才定得对（12-19 连推三版，基准预测错的都在出包时重跑 5 分钟）。每 ROLLBACK_WAIT_SECONDS 秒看一次：
#   candidate：前面提交的 dev 候选构建还在编译（两次推送相隔不到约 3.5 分钟），等它出结果，否则预测时跳过它、对着更早的
#              版本验证。最多约 8 分钟，等不到照旧往下走（只是出包时复用不上）
#   release：  前一版已推标签、release.yml 还在出包（plan 不再为它排队，12-19）。基准必须已发布，等它发布或出包失败；
#              约 25 分钟等不到就不出包，免得发布包写的回滚基准对不上它上线后的生产
wait_s=${ROLLBACK_WAIT_SECONDS:-20}
if [[ $mode == candidate ]]; then
  for ((i = 0; i < ${ROLLBACK_WAIT_TRIES:-24}; i++)); do
    busy=$(gh api "repos/$GITHUB_REPOSITORY/actions/workflows/panel-candidate.yml/runs?branch=dev&event=push&per_page=20" \
      --jq '.workflow_runs[] | select(.status != "completed") | .head_sha' 2>/dev/null |
      grep -Fxf <(git rev-list --max-count=30 HEAD^) | head -n 1) || true
    [[ -n $busy ]] || break
    echo "等 ${busy:0:9} 的 dev 候选构建出结果，再定回滚基准"
    sleep "$wait_s"
  done
else
  for ((i = 0; ; i++)); do
    rc=0; inflight=$(bash .agents/skills/release/release.sh building-before HEAD) || rc=$?
    # 1：前面没有还在出包的标签。查不到（2）不能当成没有，照样等
    [[ $rc != 1 ]] || break
    ((i < ${ROLLBACK_WAIT_TRIES:-75})) || { echo "::error::${inflight%% *} 出包超过 $((i * wait_s)) 秒还没结束（或查不到），定不了回滚基准，这一版不出包"; exit 1; }
    echo "等 ${inflight%% *} 出完包，再定回滚基准"
    sleep "$wait_s"
  done
fi
# 等的这几分钟里生产可能换了版、前一版可能发布了：按此刻的标签预测，不用 checkout 时的（12-24 v2026.12.1798114875
# 等了 16 分钟，没看到期间推的 prod/，把只换前端的上一版当成整包，恢复程序记错，生产升级计划因此对不上认领）
git fetch --quiet --force origin '+refs/tags/*:refs/tags/*'
base="$(bash .agents/skills/release/release.sh predicted-base HEAD $pending)"
read -r base base_commit extra <<<"$base"
[[ -z ${extra:-} ]]
if [[ -n ${base_commit:-} ]]; then
  # 只有 --pending 会给出还没打标签的基准；标签已经有了就必须指向同一个提交
  [[ $mode == candidate && $base =~ ^v[0-9][0-9.]*$ && $base_commit =~ ^[0-9a-f]{40}$ ]]
  git merge-base --is-ancestor "$base_commit" HEAD^
  if ! git rev-parse -q --verify "refs/tags/$base" >/dev/null; then git tag "$base" "$base_commit"; fi
  [[ $(git rev-parse "refs/tags/$base^{commit}") == "$base_commit" ]]
fi
if [ -z "$base" ]; then
  logical=$(bash .agents/skills/release/release.sh production-base)
  [[ -z $logical ]] || { echo "::error::生产版 $logical 缺少程序基准"; exit 1; }
  base=$(gh release list --exclude-drafts --limit 100 --json tagName --jq '.[].tagName' | while read -r tag; do
    if git merge-base --is-ancestor "refs/tags/$tag" HEAD^; then echo "$tag"; break; fi
  done)
fi
digest="" proof=""
if [ -n "$base" ]; then
  [[ $base =~ ^v[0-9A-Za-z._-]+$ ]]
  git merge-base --is-ancestor "refs/tags/$base" HEAD^
  name="pandora-panel_${base}_linux_${ARCH}"
  commit=$(git rev-parse --verify "refs/tags/$base^{commit}")
  proof="$ARCH-$base-$commit"
  export ROLLBACK_CANDIDATE_BIN="$RUNNER_TEMP/candidate"
  if sum=$(gh release view "$base" --json assets --jq ".assets[] | select(.name==\"$name.tar.gz\") | .digest" 2>/dev/null) &&
     [[ $sum =~ ^sha256:[0-9a-f]{64}$ ]]; then
    gh release download "$base" -p "$name.tar.gz" -D "$RUNNER_TEMP"
    echo "${sum#sha256:}  $RUNNER_TEMP/$name.tar.gz" | sha256sum -c -
    # 先核来源证明再取程序：执行它要靠它（预测基准可能是还没上生产的 Release），复用凭据也要靠它——凭据可能是在
    # 未签名的候选上实跑的，只有这份有来源证明的包里正是同一个程序，结论才算在它身上（12-19 审查）
    gh attestation verify "$RUNNER_TEMP/$name.tar.gz" --repo "$GITHUB_REPOSITORY" \
      --signer-workflow "$GITHUB_REPOSITORY/.github/workflows/release.yml" \
      --source-ref "refs/tags/$base" --source-digest "$commit" --deny-self-hosted-runners
    tar xOzf "$RUNNER_TEMP/$name.tar.gz" "$name/bin/pandora" > "$ROLLBACK_CANDIDATE_BIN"
    digest=$(sha256sum "$ROLLBACK_CANDIDATE_BIN" | cut -c1-64)
    # 凭据只在它记的程序摘要正是发布包里这个程序时复用
    if [[ $mode == release ]] && reused=$(bash .github/scripts/release-proof.sh "$proof") && [[ $reused == "$digest" ]]; then
      echo "$ARCH=$base:$digest" >> "$GITHUB_OUTPUT"
      exit 0
    fi
  elif [[ $mode == candidate ]] && cv=$(bash .github/scripts/panel-candidate.sh "$commit" plan) &&
       [[ $cv =~ ^v[0-9A-Za-z._-]+$ ]] && id=$(bash .github/scripts/panel-candidate.sh "$commit" "$cv") &&
       gh run download "$id" -n "candidate-1-$ARCH" -D "$RUNNER_TEMP/base" &&
       (cd "$RUNNER_TEMP/base" && sha256sum --strict -c "$ARCH.sha256"); then
    # 基准还在出包：候选号等于标签时它出包复用的就是这个候选程序。plan 取了新号、完整重编的（候选号对不上标签，
    # 12-24 v2026.12.1798116106 的候选号是 1798115826），候选与发布包是同一份源码、只差编进去的版本号，照样拿它实跑；
    # 凭据记的是候选的摘要，出包时与发布包对不上，原地重跑（不等出包：前面排着几版时要等很久）
    cp "$RUNNER_TEMP/base/pandora-panel_${cv}_linux_${ARCH}/bin/pandora" "$ROLLBACK_CANDIDATE_BIN"
    digest=$(sha256sum "$ROLLBACK_CANDIDATE_BIN" | cut -c1-64)
  else
    echo "::error::取不到 $base 的程序：没有发布包，也没有它的 dev 候选"
    exit 1
  fi
  chmod 0555 "$ROLLBACK_CANDIDATE_BIN"
  proof="$proof-$digest"
fi
verdict="" from=""
for attempt in 1 2; do
  rc=0; out="$RUNNER_TEMP/rollback-compat.$attempt.log"
  ROLLBACK_COMPAT_OUT="$RUNNER_TEMP/rollback-compat.env" timeout 35m \
    bash .github/scripts/rollback-compat.sh ${base:+"$base"} 2>&1 | tee "$out" || rc=$?
  verdict="$(sed -n 's/^rollback-compat: \([a-z]*\) .*/\1/p' "$out" | tail -n 1)"
  # broken 与 registered 是确定的结论，重试不会变；出错、超时（没有结论行）才重试
  case "$verdict" in ok | skipped | broken | registered) break ;; esac
  echo "::warning::回滚兼容检查第 $attempt 次没有结论（退出码 $rc），重试"
done
[ ! -f "$RUNNER_TEMP/rollback-compat.env" ] || from="$(sed -n 's/^PANDORA_ROLLBACK_SWAP_FROM=//p' "$RUNNER_TEMP/rollback-compat.env")"
case "$verdict" in
  ok) [[ $rc == 0 && -n $digest && $from == "$base" ]]
      echo "proof=$proof" >> "$GITHUB_OUTPUT"
      echo "$ARCH=$from:$digest" >> "$GITHUB_OUTPUT" ;;
  skipped) [[ $rc == 0 && -z $base ]] ;;
  *) echo "::error::回滚兼容检查结论 ${verdict:-出错}：生产的程序跑不了这一版的库，回滚要退迁移。这一版不出包，拆成扩展再收缩（先加新的、保留旧的，下一版再删）"
     exit 1 ;;
esac
