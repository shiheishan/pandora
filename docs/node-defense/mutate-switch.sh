#!/bin/bash
# 防御开关路径变异检查：每个变异体必须被测试杀死（出现 FAIL）。
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
run() { # name dir file pkgregex sedexpr [测试包，相对变异文件所在目录]
  local dir="$PANDORA_REPO/$2"
  cd "$dir" || exit 97
  if [ ! -f "$3" ]; then echo "MISSING  $1 ($3)"; survived=$((survived+1)); return; fi
  cp "$3" /tmp/mut.bak
  sed -i "$5" "$3"
  if cmp -s "$3" /tmp/mut.bak; then echo "$1: NO-CHANGE (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test "${6:-.}" -count=1 -run "$4" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mut.bak "$3"
  case "$out" in
    *"build failed"*) echo "BADBUILD $1 => $out"; survived=$((survived+1)) ;;
    *"--- FAIL"*) echo "KILLED   $1" ;;
    *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;;
  esac
}

# 节点内核：面板开关与本地配置的合并
K='TestPanelDefense|TestSetDefenseConfig|TestParseDefenseConfig'
run local-master-cap-off pdnd/kernel defense_panel.go "$K" 's/if p.Master < merged.Master {/if true {/'
run min-across-panels-becomes-max pdnd/kernel defense_panel.go "$K" 's/if first || p.Levels\[l\] < levels\[l\] {/if first || p.Levels[l] > levels[l] {/'
run stale-revision-accepted pdnd/kernel defense_panel.go "$K" 's/old.Revision > p.Revision {/old.Revision > p.Revision+1<<40 {/'
# forget-keeps-panel 已删：ForgetPanelDefense 自 1f64510f 起只在 defense_helpers_test.go 给测试用。
run panel-level-ignored pdnd/kernel defense_panel.go "$K" 's/merged.Levels\[l\] = levels\[l\]/merged.Levels[l] = merged.Levels[l]/'
run applied-revision-zero pdnd/kernel defense_panel.go "$K" 's/return panelDefenses\[consumer\].Revision/return 0/'

# 节点：只在协商 defense_v1 后应用、不合法的丢弃
N='TestDefenseSettings'
run node-ignores-negotiation pdnd/node defense_report.go "$N" 's/if !s.defenseNegotiated || d == nil {/if d == nil {/'
# 等价变异体：非法设置时内核状态本来就没变，只差一条日志文案，故不计。
#run node-applies-invalid pdnd/node defense_report.go "$N" '/ApplyPanelDefense(s.serverID/,$ s/if err != nil {/if false {/'

# 面板：下发与保存
P='TestDefenseSettings|TestUpdateDefenseSettings|TestDefenseOverview|TestDefenseGroup|TestEffectiveDefense'
run push-ignores-revision panel/internal/module/node/service session_defense.go "$P" 's/if cur.Revision <= s.defenseSent {/if false {/'
run push-ignores-negotiation panel/internal/module/node/service session_defense.go "$P" 's/if !s.defenseV1 {/if false {/'
run push-not-recorded panel/internal/module/node/service session_defense.go "$P" 's/s.defenseSent = max(s.defenseSent, cur.Revision)/_ = cur/'
run round-no-push panel/internal/module/node/service session_epoch.go "$P" 's/m.pushDefenseAll(ctx, ids)/_ = ids/'
run validation-off panel/internal/module/node/service defense_settings.go "$P" 's/if !validDefenseMode(v) {/if v == "no-such-mode" {/'
run unchanged-bumps-revision panel/internal/module/node/service defense_settings.go "$P" 's/if old.Mode == next.Mode \&\& /if false \&\& old.Mode == next.Mode \&\& /'
run no-config-epoch panel/internal/module/node/service defense_settings.go "$P" 's/s.MarkConfigChanged(ctx)/_ = ctx/'
# 面板：修改原因（DEF-701-a）必须真的必填、真的落库、真的进审计
run note-not-required panel/internal/module/node/service defense_settings.go "$P" 's/if note == "" {/if false {/'
run note-length-bytes panel/internal/module/node/service defense_settings.go "$P" 's/utf8.RuneCountInString(note) > defenseRuleNoteMax/len(note) > defenseRuleNoteMax \&\& utf8.RuneCountInString(note) >= 0/'
run note-not-trimmed panel/internal/module/node/service defense_settings.go "$P" 's/note := strings.TrimSpace(in.Note)/note := in.Note + strings.TrimSpace("")/'
run note-not-persisted panel/internal/module/node/service defense_settings.go "$P" 's/Level5: in.Level5, Note: note}/Level5: in.Level5, Note: ""}/'
run note-missing-from-audit panel/internal/module/node/service defense_settings.go "$P" 's/"reason": note,//'
run note-not-returned panel/internal/module/node/service defense_settings.go "$P" 's/Note: r.Note, UpdatedAt: r.UpdatedAt.UTC()/UpdatedAt: r.UpdatedAt.UTC()/'
# 面板：权限组覆盖（DEF-701-b）。合并与下发修订号的逻辑在 repo 的 SQL 里，测试在 service 包，所以第 6 个参数指过去。
G='TestDefenseGroup|TestEffectiveDefense'
S=panel/internal/module/node/service
R=panel/internal/module/node/repo
run g-merge-takes-highest $R defense_settings.go "$G" 's/const defenseUnrank = `CASE WHEN min(r) = 0 THEN/const defenseUnrank = `CASE WHEN max(r) = 0 THEN/' ../service
run g-delete-doesnot-advance-push $R defense_settings.go "$G" 's/push_revision = nextval(.node_defense_settings_push_seq.),$/push_revision = push_revision,/' ../service
run g-upsert-doesnot-bump-revision $R defense_settings.go "$G" 's/revision = g.revision + 1,/revision = 1,/' ../service
run g-disabled-pool-accepted $R defense_settings.go "$G" 's/WHERE id = ? AND status <> .disabled./WHERE id = ?/' ../service
run g-effective-ignores-pool-push $R defense_settings.go "$G" 's/GREATEST(base.push_revision, COALESCE((SELECT max(push_revision)/COALESCE((SELECT max(push_revision)/' ../service
run g-note-not-required $S defense_settings.go "$G" 's/if note == "" {/if false {/' .
run g-group-note-not-audited $S defense_settings.go "$G" 's/"reason":   note,/"reason":   "",/'
run g-unchanged-bumps-revision $S defense_settings.go "$G" 's/if found \&\& cur.Mode == in.Mode/if found || cur.Mode == in.Mode/' .
run g-delete-without-reason $S defense_settings.go "$G" 's/if note == "" {/if false {/' .
echo "survivors/bad=$survived"
