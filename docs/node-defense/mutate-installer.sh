#!/bin/bash
# 安装器脚本里内核层防御部分（DEF-504，panel/internal/module/node/service/pdnd_install.sh.tmpl）的变异检查：每个变异体必须被
# pdnd_install_defense_test.go / pdnd_install_script_test.go 杀死。需要 bash 4+（面板测试自己会在不满足时跳过，所以变异会存活）。
# 真 systemd 里的安装 / 重装 / 卸载由 lab/installer-defense-e2e.sh 另外覆盖（本脚本测不到）。
# 用法：bash mutate-installer.sh [名字过滤]
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
FILTER="${1:-}"
D=panel/internal/module/node/service
F=pdnd_install.sh.tmpl
RE='InstallScript'
run() { # name expr
  [ -n "$FILTER" ] && [[ "$1" != *$FILTER* ]] && return
  cd "$PANDORA_REPO/$D" || exit 97
  if [ ! -f "$F" ]; then echo "MISSING  $1 ($F)"; survived=$((survived+1)); return; fi
  cp "$F" /tmp/muti.bak
  sed -i "$2" "$F"
  if cmp -s "$F" /tmp/muti.bak; then echo "NO-CHANGE $1 (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test . -count=1 -run "$RE" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/muti.bak "$F"
  case "$out" in
    *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;;
    *"build failed"*) echo "BADBUILD $1 => $out"; survived=$((survived+1)) ;;
    *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;;
  esac
}

run w-flag-ignored 's/\$KERNEL_DEFENSE -eq 1 || -f "\${UNIT_DIR}\/\${DEFENSE_UNIT}.path"/-f "${UNIT_DIR}\/${DEFENSE_UNIT}.path"/'
run w-existing-ignored 's/\$KERNEL_DEFENSE -eq 1 || -f "\${UNIT_DIR}\/\${DEFENSE_UNIT}.path"/$KERNEL_DEFENSE -eq 1/'
run w-always 's/\$KERNEL_DEFENSE -eq 1 || -f "\${UNIT_DIR}\/\${DEFENSE_UNIT}.path"/1 -eq 1/'
run s-stage-always 's/^  if \[\[ \$DEFENSE_WANTED -eq 1 \]\]; then$/  if true; then/'
run s-stage-never 's/^  if \[\[ \$DEFENSE_WANTED -eq 1 \]\]; then$/  if false; then/'
run c-dir-mode 's/install -d -o pandora -g pandora -m 0750 "\$DEFENSE_DIR"/install -d -o pandora -g pandora -m 0755 "$DEFENSE_DIR"/'
run c-dir-owner 's/install -d -o pandora -g pandora -m 0750 "\$DEFENSE_DIR"/install -d -o root -g root -m 0750 "$DEFENSE_DIR"/'
run c-config-not-enabled 's/^      pandora_set_kernel_fw on$/      :/'
run c-config-always 's/^    if \[\[ \$KERNEL_DEFENSE -eq 1 \]\]; then$/    if true; then/'
run f-already-set-not-detected 's/if \[\[ "\$trimmed" == \*"\$to"\* \]\]; then/if false; then/'
run f-hand-written-overwritten 's/elif \[\[ "\$body" == \*'"'"'"kernel_fw"'"'"'\* \]\]; then/elif false; then/'
run f-off-creates-file 's/^  elif \[\[ "\$want" == off \]\]; then$/  elif false; then/'
run f-empty-not-handled 's/elif \[\[ -z "\$trimmed" || "\$trimmed" == "{}" \]\]; then/elif false; then/'
run f-insert-comma 's/ins "," substr/ins substr/'
run f-flip-direction 's/if \[\[ "\$want" == on \]\]; then from="\$off"; to="\$on"; else from="\$on"; to="\$off"; fi/from="$off"; to="$on"/'
run f-perm 's/^  chmod 0640 "\${f}.new"$/  chmod 0644 "${f}.new"/'
run p-no-nft-check 's/command -v nft >\/dev\/null || die "开启内核层防御需要 nft/true "开启内核层防御需要 nft/'
run p-nft-always 's/^  if \[\[ \$KERNEL_DEFENSE -eq 1 \]\]; then$/  if true; then/'
run a-conflict-allowed 's/\[\[ \$KERNEL_DEFENSE -eq 0 \]\] || die "--kernel-defense 与 --uninstall-kernel-defense 不能同时给" 2/true/'
run a-uninstall-needs-panel '0,/^  if \[\[ \$UNINSTALL_DEFENSE -eq 1 \]\]; then$/{s//  if false; then/}'
run a-uninstall-dry-run 's/echo "dry run: uninstall-kernel-defense"/echo "dry run: nothing"/'
run a-dry-run-field 's/ kernel_defense=\$KERNEL_DEFENSE"/"/'
run u-timer-not-enabled 's/systemctl enable --now "\${DEFENSE_UNIT}.path" "\${DEFENSE_UNIT}.timer"/systemctl enable --now "${DEFENSE_UNIT}.path"/'
run u-heredoc-service 's/^SystemCallFilter=@system-service$/SystemCallFilter=@system-service @privileged/'
run u-heredoc-path 's/^PathChanged=\/var\/lib\/pandora-native\/defense\/rules.json$/PathChanged=\/var\/lib\/pandora-native\/defense\/rules.json.x/'
run u-heredoc-timer 's/^OnUnitActiveSec=60s$/OnUnitActiveSec=30s/'
echo "survivors/bad: $survived"
