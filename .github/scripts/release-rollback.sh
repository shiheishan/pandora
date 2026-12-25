#!/usr/bin/env bash
set -euo pipefail
# 回滚兼容检查跑在哪个程序上：dev 推送（candidate）与正式发版（release）用同一个基准（release.sh predicted-base），
# 凭据按「架构-基准-基准提交」记，后面跟实跑的程序摘要。查询失败不能当成首次部署。
# 一次只有一版在路上（release.sh in_flight，2026-12-24）：正式发版时前面没有别的版本在出包，基准就是生产在跑的程序，
# 不用等、不用猜（之前每一版等前一版出完包再定基准，连推时逐版排队，12-24 有 3 版等了约 27 分钟后失败、没出包）。
#   candidate：基准已发布就用发布包里的程序（先核来源证明）；在路上的那一版还在出包（--pending）就用它的 dev 候选程序，
#              它上线后正是下一版出包时的生产。候选没有签名，凭据只记它的摘要。它的候选取不到（那个提交没有首次成功的
#              候选构建、产物过期）时改对已发布的基准验证，不让 dev 变红：出包时基准对不上，在那里完整重跑
#              （12-24 12:43 到 13:09Z 在路上那一版的候选取不到，dev 的这项检查连红 7 次推送，期间一版都发不出）
#   release：  基准必须已发布。核过发布包的来源证明后取程序算摘要，等于凭据里的摘要才复用（候选与发布包是同一个
#              程序时才成立）；对不上、没有凭据就原地完整验证
# candidate 跑两回：每次 dev 推送一回；打完标签后 dev 上还有没进这一版的出包改动时，在 dev 头上补跑一回
# （workflow_dispatch，release.sh ship 打印 preverify dev、auto-release.yml 派发）。那些改动推送时对着的是更早的基准，
# 出包时生产已是刚打标签的这一版；补跑的这回对着它验，凭据到出包时正好对上（release-proof.sh）
mode=${1:?用法：release-rollback.sh <candidate|release>}
[[ $mode == candidate || $mode == release ]]
pending=""
if [[ $mode == candidate ]]; then pending=--pending; fi
# 检出之后隔了装工具的时间，生产可能换了版：按此刻的标签定基准，不用 checkout 时的（12-24 v2026.12.1798114875
# 用了开工时的标签，没看到期间推的 prod/，恢复程序记错，生产升级计划因此对不上认领）
git fetch --quiet --force origin '+refs/tags/*:refs/tags/*'
base="$(bash .agents/skills/release/release.sh predicted-base HEAD $pending)"
# 基准只能是一个已有的标签（还没打标签的提交不当基准）
[[ $base != *[[:space:]]* ]]
if [ -z "$base" ]; then
  logical=$(bash .agents/skills/release/release.sh production-base)
  [[ -z $logical ]] || { echo "::error::生产版 $logical 缺少程序基准"; exit 1; }
  base=$(gh release list --exclude-drafts --limit 100 --json tagName --jq '.[].tagName' | while read -r tag; do
    if git merge-base --is-ancestor "refs/tags/$tag" HEAD^; then echo "$tag"; break; fi
  done)
fi
digest="" proof=""
# 最多两轮：第二轮只在 dev 推送取不到在路上那一版的程序时走，换成已发布的基准
while [ -n "$base" ]; do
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
    # 先核来源证明再取程序：执行它要靠它（基准可能是还没上生产的 Release），复用凭据也要靠它——凭据可能是在
    # 未签名的候选上实跑的，只有这份有来源证明的包里正是同一个程序，结论才算在它身上（12-19 审查）
    gh attestation verify "$RUNNER_TEMP/$name.tar.gz" --repo "$GITHUB_REPOSITORY" \
      --signer-workflow "$GITHUB_REPOSITORY/.github/workflows/release.yml" \
      --source-ref "refs/tags/$base" --source-digest "$commit" --deny-self-hosted-runners
    tar xOzf "$RUNNER_TEMP/$name.tar.gz" "$name/bin/pandora" > "$ROLLBACK_CANDIDATE_BIN"
    digest=$(sha256sum "$ROLLBACK_CANDIDATE_BIN" | cut -c1-64)
    # 凭据只在它记的程序摘要正是发布包里这个程序时复用：按「架构-基准-基准提交-摘要」整串去找
    if [[ $mode == release ]] && bash .github/scripts/release-proof.sh "$proof-$digest"; then
      echo "$ARCH=$base:$digest" >> "$GITHUB_OUTPUT"
      exit 0
    fi
  elif [[ -n $pending ]] && cv=$(bash .github/scripts/panel-candidate.sh "$commit" plan) &&
       [[ $cv =~ ^v[0-9A-Za-z._-]+$ ]] && id=$(bash .github/scripts/panel-candidate.sh "$commit" "$cv") &&
       gh run download "$id" -n "candidate-1-$ARCH" -D "$RUNNER_TEMP/base" &&
       (cd "$RUNNER_TEMP/base" && sha256sum --strict -c "$ARCH.sha256"); then
    # 基准还在出包：候选号等于标签时它出包复用的就是这个候选程序。plan 取了新号、完整重编的（候选号对不上标签，
    # 12-24 v2026.12.1798116106 的候选号是 1798115826），候选与发布包是同一份源码、只差编进去的版本号，照样拿它实跑；
    # 凭据记的是候选的摘要，出包时与发布包对不上，原地重跑
    cp "$RUNNER_TEMP/base/pandora-panel_${cv}_linux_${ARCH}/bin/pandora" "$ROLLBACK_CANDIDATE_BIN"
    digest=$(sha256sum "$ROLLBACK_CANDIDATE_BIN" | cut -c1-64)
  elif [[ -n $pending ]]; then
    # 在路上的那一版既没发布、候选也取不到：不带 --pending 再问一次，改对已发布的基准。问到的还是它（这几秒里它刚发布）
    # 就再取一次它的发布包；第二轮还取不到才报错
    pending=""
    settled="$(bash .agents/skills/release/release.sh predicted-base HEAD)"
    [[ -n $settled && $settled != *[[:space:]]* ]] || { echo "::error::取不到 $base 的程序：没有发布包，也没有它的 dev 候选"; exit 1; }
    [[ $settled == "$base" ]] ||
      echo "::warning::取不到在路上的 $base 的程序（还没发布，也没有它的 dev 候选），改对已发布的 $settled 验证；出包时基准对不上，在那里完整重跑"
    rm -rf -- "$RUNNER_TEMP/base"
    base=$settled
    continue
  else
    echo "::error::取不到 $base 的程序：没有发布包"
    exit 1
  fi
  chmod 0555 "$ROLLBACK_CANDIDATE_BIN"
  proof="$proof-$digest"
  break
done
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
