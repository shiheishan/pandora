#!/usr/bin/env bash
# dev 推送与正式发版都对 release.sh predicted-base 给的基准验证；凭据只在基准、标签提交与包摘要都相同时复用。
set -euo pipefail
scripts=$(realpath "$(dirname "$0")")
t=$(mktemp -d); trap 'rm -rf "$t"' EXIT
cd "$t"
git init -q
mkdir -p .agents/skills/release .github/scripts .github/workflows
cp "$scripts"/release-proof.sh .github/scripts/
cp "$scripts"/../workflows/rollback-compat.yml .github/workflows/
cat >.agents/skills/release/release.sh <<'SH'
case $1 in
  production-base) echo "${LOGICAL-v1.0.1}" ;;
  predicted-base) echo "$*" >>pb-args
    # late：等待期间 origin 上多了的标签（生产换版的 prod/）；预测要看到它
    if [[ -n $(git tag -l late) ]]; then echo v1.0.3; exit 0; fi
    if [[ -s landed ]]; then cat landed; exit 0; fi
    echo "${PREDICTED-v1.0.1}"; exit "${RC:-0}" ;;
  # inflight「<版本> <还要看几次>」：那一版还在出包；看够次数就算发布了（landed），之后预测基准是它。BB_RC=2 是查不到
  building-before) echo "$*" >>bb-args
    [[ -z ${BB_RC:-} ]] || { echo v1.0.2 x; exit "$BB_RC"; }
    [[ -s inflight ]] || exit 1
    read -r v n <inflight
    if ((n > 0)); then echo "$v $((n - 1))" >inflight; echo "$v x"; exit 0; fi
    : >inflight; echo "$v" >landed; exit 1 ;;
  *) exit 1 ;;
esac
SH
cat >.github/scripts/rollback-compat.sh <<'SH'
set -eu
[[ $(cat "$ROLLBACK_CANDIDATE_BIN") == "$1" ]]
echo "$1" >>checks
if [[ ${BROKEN:-} == "$1" ]]; then echo "rollback-compat: broken $1"; exit 1; fi
echo "PANDORA_ROLLBACK_SWAP_FROM=$1" > "$ROLLBACK_COMPAT_OUT"
echo "rollback-compat: ok $1"
SH
export ARCH=${ARCH:-amd64} GITHUB_REPOSITORY=test/panel GITHUB_OUTPUT=$t/output
for v in v1.0.1 v1.0.2 v1.0.3; do
  git -c user.name=test -c user.email=test@example.invalid commit --allow-empty -qm "$v"
  git tag "$v"
  name=pandora-panel_${v}_linux_${ARCH}
  mkdir -p "$name/bin"
  echo "$v" > "$name/bin/pandora"
  tar czf "$name.tar.gz" "$name"
done
git init -q --bare "$t/origin.git"; git remote add origin "$t/origin.git"
export GITHUB_SHA=$(git rev-parse HEAD)
gh() {
  case "$1 $2" in
    'release list') echo v1.0.2 ;;
    'release view') [[ ${READY:-yes} == yes && $3 != "${UNPUBLISHED:-}" ]] || return 1
      echo "sha256:$(sha256sum "pandora-panel_${3}_linux_${ARCH}.tar.gz" | cut -c1-64)" ;;
    'attestation verify') echo "$*" >>attested
      [[ $3 =~ pandora-panel_(v[0-9.]+)_linux_ ]] || return 1
      local v=${BASH_REMATCH[1]}
      [[ ${DENY:-} != yes && $* == *"--repo test/panel --signer-workflow test/panel/.github/workflows/release.yml --source-ref refs/tags/$v --source-digest $(git rev-parse "$v") --deny-self-hosted-runners" ]] ;;
    'release download') echo "$3" >>downloads; cp "$5" "$7/" ;;
    'run download') [[ $3 =~ ^8[01]$ && $5 == "candidate-1-$ARCH" ]] || return 1; echo "$3" >>downloads
      if [[ $3 == 80 ]]; then cp -r cand/. "$7/"; else cp -r cand81/. "$7/"; fi ;;
    # cand-busy：前一个提交的候选还要编几轮（假 gh 不跑 --jq，直接给 head_sha）
    api*/workflows/panel-candidate.yml/runs*) if [[ -s cand-busy ]] && (($(<cand-busy) > 0)); then
        echo $(($(<cand-busy) - 1)) >cand-busy; git rev-parse HEAD^; fi ;;
    api*/runs/75/artifacts) jq -n --arg name "rollback-1-$PROOF" '{artifacts:[{name:$name,expired:false}]}' ;;
    api*/workflows/*) jq -n --arg sha "$GITHUB_SHA" '{workflow_runs:[{id:75,run_attempt:1,path:".github/workflows/rollback-compat.yml",
      head_repository:{full_name:"test/panel"},head_branch:"dev",event:"push",head_sha:$sha,status:"completed",conclusion:"success"}]}' ;;
    *) return 1 ;;
  esac
}
export -f gh
run() {
  : >output; : >downloads; : >checks; : >attested
  RUNNER_TEMP=$(mktemp -d "$t/run.XXXXXX") bash "$scripts/release-rollback.sh" "$1"
  cat output
}
fails() {
  : >output; : >checks
  if RUNNER_TEMP=$(mktemp -d "$t/run.XXXXXX") bash "$scripts/release-rollback.sh" "$1"; then echo "应当失败：$*"; exit 1; fi
  [[ ! -s output ]]
}
# dev 推送对预测基准实跑，执行旧程序之前核来源证明，交出凭据。
run candidate
[[ $(cat checks) == v1.0.1 && -s attested ]]
export PROOF=$(sed -n 's/^proof=//p' output)
expected=$(echo v1.0.1 | sha256sum | cut -c1-64)
[[ $PROOF == "$ARCH-v1.0.1-$(git rev-parse v1.0.1)-$expected" ]]
grep -qx 'predicted-base HEAD --pending' pb-args
# 发版时基准没变、发布包里的程序正是凭据记的那个：核过包的来源证明后复用凭据，不重跑、不执行
: >pb-args
run release
[[ $(cat downloads) == v1.0.1 && ! -s checks && -s attested ]]
grep -Fxq "$ARCH=v1.0.1:$expected" output
grep -qx 'predicted-base HEAD' pb-args
# 凭据记的程序摘要不是发布包里这个（候选与发布包不是同一个程序）：不复用，核来源证明后原地验证
PROOF="${PROOF%-*}-$(printf 0%.0s {1..64})" run release
[[ $(cat checks) == v1.0.1 && -s attested ]]
# dev 之后基准变了（在途那一版先上了生产）：旧凭据不能命中，原地验证新基准。
PREDICTED=v1.0.2 run release
[[ $(cat downloads) == v1.0.2 && $(cat checks) == v1.0.2 ]]
grep -Fxq "$ARCH=v1.0.2:$(echo v1.0.2 | sha256sum | cut -c1-64)" output
# 凭据绑在程序上：包里别的文件变了、程序没变照样复用（检查只执行包里的程序，脚本与收权 SQL 取自基准标签的源码）；
# 程序变了就不能沿用原凭据
name=pandora-panel_v1.0.1_linux_${ARCH}
echo changed >"$name/metadata"
tar czf "$name.tar.gz" "$name"
run release
[[ ! -s checks ]]
echo v1.0.1 >>"$name/bin/pandora"
tar czf "$name.tar.gz" "$name"
: >attested; fails release
[[ -s attested ]]
printf 'v1.0.1\n' >"$name/bin/pandora"; tar czf "$name.tar.gz" "$name"
# 来源证明不过、取不到包摘要、检查不过、算不出基准：都不交凭据。
DENY=yes fails candidate; [[ ! -s checks ]]
READY=no fails candidate; [[ ! -s checks ]]
PROOF=none BROKEN=v1.0.1 fails release; [[ $(cat checks) == v1.0.1 ]]
for mode in candidate release; do
  RC=1 fails "$mode"
  PREDICTED='' fails "$mode"
  # 从没上过生产：退回离这次提交最近的已发布 Release
  PREDICTED='' LOGICAL='' run "$mode"
  grep -q "^$ARCH=v1.0.2:" output
done
# 基准还在出包（v1.0.2 有标签、还没发布）：dev 用它的候选程序实跑，不核来源证明（候选没有签名），凭据记候选的摘要；
# 它发布后包里正是这个程序，出包时复用。候选取不到就报错、不交凭据
mkdir -p cand/pandora-panel_v1.0.2_linux_$ARCH/bin .github/scripts
echo v1.0.2 >cand/pandora-panel_v1.0.2_linux_$ARCH/bin/pandora
(cd cand && sha256sum pandora-panel_v1.0.2_linux_$ARCH/bin/pandora >"$ARCH.sha256")
printf '[[ $1 == %s ]] || exit 1; case $2 in plan) echo v1.0.2 ;; v1.0.2) echo 80 ;; *) exit 1 ;; esac\n' "$(git rev-parse v1.0.2)" >.github/scripts/panel-candidate.sh
PREDICTED=v1.0.2 UNPUBLISHED=v1.0.2 run candidate
[[ $(cat checks) == v1.0.2 && ! -s attested && $(cat downloads) == 80 ]]
export PROOF=$(sed -n 's/^proof=//p' output)
[[ $PROOF == "$ARCH-v1.0.2-$(git rev-parse v1.0.2)-$(echo v1.0.2 | sha256sum | cut -c1-64)" ]]
PREDICTED=v1.0.2 run release
[[ $(cat downloads) == v1.0.2 && ! -s checks && -s attested ]]
# 发布包的来源证明不过：凭据再对也不复用（候选上实跑的结论只能算在有来源证明的同一个程序上）
: >attested; PREDICTED=v1.0.2 DENY=yes fails release
[[ -s attested && ! -s checks ]]
PREDICTED=v1.0.2 UNPUBLISHED=v1.0.2 fails release
# 基准取了新号、完整重编（plan 时序倒置，12-24 v2026.12.1798116106 指向的提交的候选号是 1798115826）：候选号对不上标签，
# 也用这个提交的候选程序实跑（同一份源码，只差编进去的版本号），凭据记候选的摘要；出包时发布包摘要对不上就原地重跑
mkdir -p cand81/pandora-panel_v1.0.15_linux_$ARCH/bin
echo v1.0.2 >cand81/pandora-panel_v1.0.15_linux_$ARCH/bin/pandora
(cd cand81 && sha256sum pandora-panel_v1.0.15_linux_$ARCH/bin/pandora >"$ARCH.sha256")
printf 'case $2 in plan) [[ $1 == %s ]] && echo v1.0.15 ;; v1.0.15) [[ $1 == %s ]] && echo 81 ;; *) exit 1 ;; esac\n' \
  "$(git rev-parse v1.0.2)" "$(git rev-parse v1.0.2)" >.github/scripts/panel-candidate.sh
PREDICTED=v1.0.2 UNPUBLISHED=v1.0.2 run candidate >/dev/null
[[ $(cat checks) == v1.0.2 && ! -s attested && $(cat downloads) == 81 ]]
grep -qx "proof=$ARCH-v1.0.2-$(git rev-parse v1.0.2)-$(echo v1.0.2 | sha256sum | cut -c1-64)" output
# 发版时前一版 v1.0.2 还在出包（plan 不再为它排队，12-19 e504f83f3 干等 6.5 分钟）：已发布的最新还是 v1.0.1，
# 等 v1.0.2 发布后对它定基准、复用 dev 在它候选上的凭据，不对着 v1.0.1 重跑；一直出不完就不出包
echo 'v1.0.2 2' >inflight; : >bb-args
ROLLBACK_WAIT_SECONDS=0 run release
[[ $(cat downloads) == v1.0.2 && ! -s checks && $(wc -l <bb-args) == 3 ]]
rm -f landed
echo 'v1.0.2 9' >inflight
ROLLBACK_WAIT_SECONDS=0 ROLLBACK_WAIT_TRIES=3 fails release; [[ ! -s checks ]]
: >inflight
# 查不到在出包的标签不能当成没有：等，等不到不出包
BB_RC=2 ROLLBACK_WAIT_SECONDS=0 ROLLBACK_WAIT_TRIES=2 fails release; [[ ! -s checks ]]
# 基准还没打标签（上一个提交的 CI 还没绿，12-19 连推时三版因此对错基准）：predicted-base --pending 给出「<版本> <提交>」，
# 本机打轻量标签给检查用，候选程序实跑，凭据键里是候选定的版本号与那个提交；出包时它已发布，复用
git -c user.name=test -c user.email=test@example.invalid commit --allow-empty -qm next
u=$(git rev-parse HEAD^)
mkdir -p cand/pandora-panel_v1.0.4_linux_$ARCH/bin
echo v1.0.4 >cand/pandora-panel_v1.0.4_linux_$ARCH/bin/pandora
(cd cand && sha256sum pandora-panel_v1.0.4_linux_$ARCH/bin/pandora >"$ARCH.sha256")
printf '[[ $1 == %s ]] || exit 1; case $2 in plan) echo v1.0.4 ;; v1.0.4) echo 80 ;; *) exit 1 ;; esac\n' "$u" >.github/scripts/panel-candidate.sh
export GITHUB_SHA=$(git rev-parse HEAD)
PREDICTED="v1.0.4 $u" UNPUBLISHED=v1.0.4 run candidate
[[ $(cat checks) == v1.0.4 && ! -s attested && $(cat downloads) == 80 && $(git rev-parse v1.0.4) == "$u" ]]
export PROOF=$(sed -n 's/^proof=//p' output)
[[ $PROOF == "$ARCH-v1.0.4-$u-$(echo v1.0.4 | sha256sum | cut -c1-64)" ]]
name=pandora-panel_v1.0.4_linux_${ARCH}
mkdir -p "$name/bin"; echo v1.0.4 >"$name/bin/pandora"; tar czf "$name.tar.gz" "$name"
PREDICTED=v1.0.4 run release
[[ $(cat downloads) == v1.0.4 && ! -s checks && -s attested ]]
# 出包时不会有没打标签的基准；本机已有同名标签却指向别的提交：都不交凭据
PREDICTED="v1.0.4 $u" fails release
PREDICTED="v1.0.4 $(git rev-parse v1.0.1)" UNPUBLISHED=v1.0.4 fails candidate; [[ ! -s checks ]]
rm .github/scripts/panel-candidate.sh
PREDICTED=v1.0.2 UNPUBLISHED=v1.0.2 fails candidate; [[ ! -s checks ]]
# dev 连推间隔短于候选构建（约 3.5 分钟）：前一个提交的候选还在编，等它出结果再预测基准
echo 2 >cand-busy
ROLLBACK_WAIT_SECONDS=0 run candidate
[[ $(cat cand-busy) == 0 && $(cat checks) == v1.0.1 ]]
# 等前一版出包的这段时间里生产换了版（12-24 v2026.12.1798114875 等了 16 分钟，用的还是开工时的标签，没看到
# prod/v2026.12.1798114614，把只换前端的 1798114745 当成整包、恢复程序记错）：预测基准前先取一次最新标签
git push -q origin v1.0.1:refs/tags/late
PROOF=none run release >/dev/null
[[ $(cat checks) == v1.0.3 && $(git rev-parse late) == "$(git rev-parse v1.0.1)" ]]
git tag -d late >/dev/null; git push -q origin :refs/tags/late
echo '回滚兼容基准：预测基准、凭据复用与失效通过'
