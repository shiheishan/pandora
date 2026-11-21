#!/bin/bash
# 面板侧规则下发（DEF-401/405/406）变异检查：编译签发、显式规则、决策、纯决策函数、前缀展开。每个变异体必须被测试杀死。
# 用法：bash mutate-rules-panel.sh [名字过滤]
# run 的第 6 个参数是 go test 的包路径（相对变异文件所在目录，默认当前包）；expr 以 perl: 开头时用 perl -0，否则 sed。
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
FILTER="${1:-}"
run() { # name dir file regex expr [pkg]
  [ -n "$FILTER" ] && [[ "$1" != *$FILTER* ]] && return
  cd "$PANDORA_REPO/$2" || exit 97
  if [ ! -f "$3" ]; then echo "MISSING  $1 ($2/$3)"; survived=$((survived+1)); return; fi
  cp "$3" /tmp/mutp.bak
  if [[ "$5" == perl:* ]]; then perl -0pi -e "${5#perl:}" "$3"; else sed -i "$5" "$3"; fi
  if cmp -s "$3" /tmp/mutp.bak; then echo "NO-CHANGE $1 (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test "${6:-.}" -count=1 -run "$4" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mutp.bak "$3"
  case "$out" in
    *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;;
    *"build failed"*) echo "BADBUILD $1 => $out"; survived=$((survived+1)) ;;
    *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;;
  esac
}

S=panel/internal/module/security/service
RS='TestDefenseSigningKeyPG|TestCreateDefenseRule|TestPublish|TestPolicy|TestConfirmAndRevoke|TestPurgeDefenseRules|TestDecide|TestDefenseRules|TestSplitWide|TestCoveredBy|TestMatchCN|TestEvidenceFrom|TestSourcePrefixOf|TestCompile|TestListDefenseRules'
C=defense_compile.go
R=defense_rules.go
D=defense_decide.go
T=defense_rules_types.go

# --- 编译与签发 ---
run c-reissue-never $S $C "$RS" 's/now.Sub(prev.IssuedAt) < bundleReissue/true/'
run c-no-dedupe $S $C "$RS" 's/bytes.Equal(prev.ContentHash, hash)/bytes.Equal(prev.ContentHash, hash[:0])/'
run c-explicit-filter-skipped $S $C "$RS" 's/if !keptSet\[p\] {/if false {/'
run c-explicit-read-failure-ignored $S $C "$RS" 's/return out, fmt.Errorf("读豁免失败，放弃本次编译: %w", err)/err = nil/'
run c-policy-read-failure-ignored $S $C "$RS" 's/^\t\treturn fmt.Errorf("读豁免失败，放弃本次编译: %w", err)/\t\t_ = err/'
run c-policy-final-filter-skipped $S $C "$RS" 's/for i, p := range kept {/for i, p := range uncovered {/'
run c-policy-exclude-not-carved $S $C "$RS" 's/Prefixes(matchCNDatacenter, in.exempt.prefixes(), policyMaxPrefixes)/Prefixes(matchCNDatacenter, nil, policyMaxPrefixes)/'
run c-observe-bit-dropped $S $C "$RS" 's/reason |= defrules.ReasonObserve/_ = reason/'
run c-observe-always $S $C "$RS" 's/if in.policyMode == DefenseModeMonitor {/if true {/'
run c-covered-not-skipped $S $C "$RS" 's/if coveredBy(p, explicit) {/if false {/'
run c-private-policy-prefix-kept $S $C "$RS" 's/if !p.Addr().IsGlobalUnicast() || p.Addr().IsPrivate() {/if false {/'
run c-short-ttl-kept $S $C "$RS" 's/if ttl < defrules.MinTTL {/if ttl < 0 {/'
run c-manual-count-flipped $S $C "$RS" 's/if r.Origin == RuleOriginManual {/if r.Origin != RuleOriginManual {/'
run c-hash-ignores-expiry $S $C "$RS" 's/ttl = "at:" + strconv.FormatInt(now.Add(r.TTL).UnixNano(), 10)/ttl = "at"/'
run c-hash-ignores-reason $S $C "$RS" 's/ + "|" + strconv.Itoa(int(r.Reason)))/)/'
run c-hash-ignores-level $S $C "$RS" 's/strconv.Itoa(int(r.Op)) + "|" + strconv.Itoa(int(r.Level)) + "|"/strconv.Itoa(int(r.Op)) + "|"/'
run c-hash-ignores-prefix $S $C "$RS" 's/ + r.Prefix.String() + "|"/ + "|"/'
run c-hash-explicit-ttl-relative $S $C "$RS" 's/if r.ID < policyRuleIDBase {/if false {/'
run c-hash-policy-ttl-absolute $S $C "$RS" 's/if r.ID < policyRuleIDBase {/if true {/'
run c-hash-ignores-key $S $C "$RS" 's/w(keyID)/_ = keyID/'
run c-empty-first-bundle-published $S $C "$RS" 's/if !havePrev \&\& len(cb.rules) == 0 {/if false {/'
run c-seq-not-advanced $S $C "$RS" 's/seq = prev.Seq + 1/seq = prev.Seq/'
run c-config-change-not-marked $S $C "$RS" 's/s.nodes.MarkConfigChanged(ctx)/_ = ctx/'
run c-split-none $S $C "$RS" 's/step := 1 << uint(target-p.Bits())/step := 1/'
run c-split-drops-last $S $C "$RS" 's/for i := 0; i < step; i++ {/for i := 0; i < step-1; i++ {/'
run c-split-v4-offset $S $C "$RS" 's/off = 96/off = 0/'
run c-covered-exact-only $S $C "$RS" 's/for b := p.Bits(); b >= 0; b-- {/for b := p.Bits(); b >= p.Bits(); b-- {/'
run c-policy-id-collides $S $C "$RS" 's/ID: policyRuleIDBase + uint64(i) + 1/ID: policyRuleIDBase + uint64(i)*0 + 1/'
run c-policy-level-long $S $C "$RS" 's/Level: DefenseLevelTemp, Prefix: p, TTL: policyRuleTTL/Level: DefenseLevelLong, Prefix: p, TTL: policyRuleTTL/'
run c-policy-ttl $S $C "$RS" 's/policyRuleTTL \+= 24 \* time.Hour/policyRuleTTL = 48 * time.Hour/'
run c-policy-any-country $S $C "$RS" 's/ConfHigh \&\& c.Domestic/ConfHigh/'
run c-policy-low-confidence $S $C "$RS" 's/ \&\& c.Confidence == ipintel.ConfHigh//'
run c-skipped-not-counted $S $C "$RS" 's/out.skipped += len(dropped)/_ = dropped/'
run c-policy-cap-unbounded $S $C "$RS" 's/policyMaxPrefixes \+= 60000/policyMaxPrefixes = 60000000/'
run c-policy-cap-smaller $S $C "$RS" 's/policyMaxPrefixes \+= 60000/policyMaxPrefixes = 50000/'
run c-notes-dropped $S $C "$RS" 's/out.notes = append(out.notes, fmt.Sprintf("规则 #%d 与豁免重叠，未下发（%s）", r.ID, droppedWhy\[p\]))/_ = droppedWhy/'

# --- 显式规则与策略开关 ---
run r-v4-wide $S $T "$RS" 's/ruleV4MinBits = 16/ruleV4MinBits = 8/'
run r-v6-wide $S $T "$RS" 's/ruleV6MinBits = 32/ruleV6MinBits = 16/'
run r-single-v6-not-64 $S $R "$RS" 's/bits = 64 \/\/ /bits = 128 \/\/ /'
run r-private-allowed $S $R "$RS" 's/if !a.IsGlobalUnicast() || a.IsPrivate() {/if !a.IsGlobalUnicast() {/'
run r-4in6-not-unmapped $S $R "$RS" 's/if p.Addr().Is4In6() {/if false {/'
run r-level-unchecked $S $R "$RS" 's/if in.Level != DefenseLevelTemp \&\& in.Level != DefenseLevelLong {/if in.Level < 1 {/'
run r-temp-max-ttl $S $T "$RS" 's/DefenseTempMaxTTL  = 24 \* time.Hour/DefenseTempMaxTTL = 48 * time.Hour/'
run r-long-min-ttl $S $T "$RS" 's/DefenseLongMinTTL  = time.Hour/DefenseLongMinTTL = time.Second/'
run r-long-max-ttl $S $T "$RS" 's/DefenseLongMaxTTL  = 30 \* 24 \* time.Hour/DefenseLongMaxTTL = 60 * 24 * time.Hour/'
run r-note-not-trimmed $S $R "$RS" 's/note := strings.TrimSpace(in.Note)/note := in.Note/'
run r-cap-not-enforced $S $R "$RS" 's/} else if n >= DefenseRuleMax {/} else if n < 0 {/'
run r-create-exempt-unchecked $S $R "$RS" 'perl:s/if reason, err := s\.exemptionConflict\(ctx, p\); err != nil \{(.*?)if reason, err := s\.exemptionConflict\(ctx, p\); err != nil \{/if reason, err := "", error(nil); err != nil {$1if reason, err := s.exemptionConflict(ctx, p); err != nil {/s'
run r-confirm-exempt-unchecked $S $R "$RS" 'perl:s/(.*)if reason, err := s\.exemptionConflict\(ctx, p\); err != nil \{/$1if reason, err := func() (string, error) { _ = p; return "", nil }(); err != nil {/s'
run r-confirm-ttl-unbounded $S $R "$RS" 's/if lo, hi := ttlBounds(int(row.Level)); ttl < lo || ttl > hi {/if false {/'
run r-confirm-ttl-ignored $S $R "$RS" 's/use = ttl.Truncate(time.Second)/_ = ttl/'
run r-confirm-by-dropped $S $R "$RS" 's/ConfirmedBy: by, ConfirmedAt: \&now,/ConfirmedAt: \&now,/'
run r-create-audit-wrong $S $R "$RS" 's/Action: ActionDefenseRuleCreate,/Action: "x.y",/'
run r-confirm-audit-wrong $S $R "$RS" 's/Action: ActionDefenseRuleConfirm,/Action: "x.y",/'
run r-revoke-audit-wrong $S $R "$RS" 's/Action: ActionDefenseRuleRevoke,/Action: "x.y",/'
run r-policy-audit-wrong $S $R "$RS" 's/Action: ActionDefensePolicy,/Action: "x.y",/'
run r-list-window $S $R "$RS" 's/now.Add(-7\*24\*time.Hour)/now.Add(-70*24*time.Hour)/'
run r-list-expired-unlabelled $S $R "$RS" 's/rule.Status = RuleStatusExpired/_ = rule/'
run r-policy-gate-skipped $S $R "$RS" 's/if key == PolicyCNDatacenter \&\& mode == DefenseModeEnforce {/if false {/'
run r-policy-note-not-in-audit $S $R "$RS" 's/"revision": row.Revision, "reason": note, "gate": gateReasons/"revision": row.Revision, "reason": "", "gate": gateReasons/'
run r-policy-noop-not-detected $S $R "$RS" 's/if old.Mode == mode {/if false {/'
run r-not-published-after-change $S $R "$RS" 's/s.publishQuietly(ctx)/_ = ctx/'
# --- 确认 / 撤销必须写原因（DEF-701：每次写操作都要重新认证 + 原因 + 审计） ---
run r-confirm-note-optional $S $R "$RS" 's/reason, err := requireDefenseReason("确认", note)/reason, err := note, error(nil)/'
run r-revoke-note-optional $S $R "$RS" 's/reason, err := requireDefenseReason("撤销", note)/reason, err := note, error(nil)/'
run r-confirm-note-not-in-audit $S $R "$RS" 's/"ttl_seconds": row.TTLSeconds, "reason": reason/"ttl_seconds": row.TTLSeconds, "reason": reason[:0]/'
run r-revoke-note-not-in-audit $S $R "$RS" 's/"was": row.Status, "reason": reason/"was": row.Status, "reason": reason[:0]/'
run r-reason-untrimmed $S $T "$RS" 's/note = strings.TrimSpace(note)/note = strings.Trim(note, " ")/'
run r-reason-cap-off $S $T "$RS" 's/if utf8.RuneCountInString(note) > defenseRuleNoteMax {/if utf8.RuneCountInString(note) > 1<<30 {/'
# 注：ConfirmDefenseRule 里「已处理或已过期」的两道判断在 SQL（ActivateDefenseRule 的 WHERE）里还有一道，
# 去掉 Go 里的判断结果不变（同样返回冲突），是等价变异，不列入。

# --- 决策引擎 ---
run d-off-not-honoured $S $D "$RS" 's/if cfg.Mode == DefenseModeOff || cfg.Level4 == DefenseModeOff {/if cfg.Mode == "" {/'
run d-l4-off-not-honoured $S $D "$RS" 's/ || cfg.Level4 == DefenseModeOff//'
run d-min-events $S $D "$RS" 's/decideMinEvents = 20/decideMinEvents = 1/'
run d-window $S $D "$RS" 's/decideWindow    = 24 \* time.Hour/decideWindow = 1 * time.Hour/'
run d-window-long $S $D "$RS" 's/decideWindow    = 24 \* time.Hour/decideWindow = 72 * time.Hour/'
run d-max-new-ignored $S $D "$RS" 's/res.Blocked >= decideMaxNew || live >= DefenseRuleMax/live >= DefenseRuleMax/'
run d-live-cap-ignored $S $D "$RS" 's/res.Blocked >= decideMaxNew || live >= DefenseRuleMax/res.Blocked >= decideMaxNew/'
run d-exempt-ignored $S $D "$RS" 's/if conflict != "" {/if conflict == " " {/'
run d-evidence-uncapped $S $D "$RS" 's/ || len(out) > decideEvidence//'
run d-evidence-zero-points $S $D "$RS" 's/e.Points <= 0 ||/false ||/'
run d-reason-repeat-lost $S $D "$RS" 's/if d.Strikes > 1 {/if false {/'
run d-propose-never $S $D "$RS" 's/if !d.Propose {/if true {/'
run d-propose-always $S $D "$RS" 's/if !d.Propose {/if false {/'
run d-strike-age $S $D "$RS" 's/decideStrikeAge = 30 \* 24 \* time.Hour/decideStrikeAge = time.Hour/'
run d-v6-source-not-64 $S $D "$RS" 's/netip.PrefixFrom(a, 64).Masked()/netip.PrefixFrom(a, 128)/'
run d-sort-inverted $S $D "$RS" 's/profiles\[srcs\[i\]\].Score > profiles/profiles[srcs[i]].Score < profiles/'
run d-proposal-life $S $D "$RS" 's/ExpiresAt: now.Add(defenseProposalTTL)/ExpiresAt: now.Add(defenseProposalTTL*10)/'
run d-not-published $S $D "$RS" 's/if res.Blocked > 0 {/if false {/'
run d-auto-audit-wrong $S $D "$RS" 'perl:s/Action: ActionDefenseRuleAuto,/Action: "x.y",/'
run d-shared-not-counted $S $D "$RS" 's/if d.Why == defprofile.WhySharedExit {/if false {/'
run d-existing-as-blocked $S $D "$RS" 's/case !created:/case !created \&\& false:/'
# 注：prof.Band != AutoBand 的预筛与 Decide 里的判断重复（等价），不列入。

# --- 纯决策函数 ---
P=panel/internal/pkg/defprofile
DR='TestDecide'
run p-below-band-acted $P decide.go "$DR" 's/if c.Result.Band != AutoBand {/if false {/'
run p-private-acted $P decide.go "$DR" 's/if c.Kind == ipintel.KindPrivate {/if false {/'
run p-isp-auto $P decide.go "$DR" 's/ipintel.KindScanner, ipintel.KindUnknown:/ipintel.KindScanner, ipintel.KindUnknown, ipintel.KindISP:/'
run p-mobile-auto $P decide.go "$DR" 's/ipintel.KindScanner, ipintel.KindUnknown:/ipintel.KindScanner, ipintel.KindUnknown, ipintel.KindMobile:/'
run p-education-auto $P decide.go "$DR" 's/ipintel.KindScanner, ipintel.KindUnknown:/ipintel.KindScanner, ipintel.KindUnknown, ipintel.KindEducation:/'
run p-datacenter-not-auto $P decide.go "$DR" 's/case ipintel.KindDatacenter, ipintel.KindScanner/case ipintel.KindScanner/'
run p-unknown-not-auto $P decide.go "$DR" 's/ipintel.KindScanner, ipintel.KindUnknown:/ipintel.KindScanner:/'
run p-ladder-first $P decide.go "$DR" 's/10 \* time.Minute, time.Hour, 24 \* time.Hour/5 * time.Minute, time.Hour, 24 * time.Hour/'
run p-ladder-second $P decide.go "$DR" 's/10 \* time.Minute, time.Hour, 24 \* time.Hour/10 * time.Minute, 2 * time.Hour, 24 * time.Hour/'
run p-ladder-top $P decide.go "$DR" 's/10 \* time.Minute, time.Hour, 24 \* time.Hour/10 * time.Minute, time.Hour, 12 * time.Hour/'
run p-ladder-overrun $P decide.go "$DR" 's/min(strikes, len(tempLadder)-1)/min(strikes, len(tempLadder))/'
run p-strikes-not-counted $P decide.go "$DR" 's/Strikes: strikes + 1/Strikes: strikes/'
run p-propose-late $P decide.go "$DR" 's/Propose: strikes >= ProposeAfter/Propose: strikes > ProposeAfter/'
run p-propose-early $P decide.go "$DR" 's/ProposeAfter = 3/ProposeAfter = 2/'
run p-negative-strikes $P decide.go "$DR" 's/strikes := max(c.PriorStrikes, 0)/strikes := c.PriorStrikes/'
run p-level-long $P decide.go "$DR" 's/Level: 4,/Level: 5,/'
run p-proposal-ttl $P decide.go "TestDecideEscalates" 's/ProposalTTL = 7 \* 24 \* time.Hour/ProposalTTL = 30 * 24 * time.Hour/' ../../module/security/service

# --- 前缀展开 ---
I=panel/internal/pkg/ipintel
PR='Prefixes|Cidrs|Subtract'
run i-adjacent-not-merged $I prefixes.go "$PR" 's/runs\[n-1\].e.add1() == r.s {/runs[n-1].e.add1() != r.s {/'
run i-limit-off-by-one $I prefixes.go "$PR" 's/if len(out) >= limit {/if len(out) > limit {/'
run i-incomplete-returns-partial $I prefixes.go "$PR" 's/return nil, false/return out, false/'
run i-4in6-exclude-ignored $I prefixes.go "$PR" 's/if a.Is4In6() {/if false {/'
run i-v6-exclude-end $I prefixes.go "$PR" 's/s.orHostBits(128 - p.Bits())/s.orHostBits(128 - p.Bits() - 1)/'
run i-v4-exclude-end $I prefixes.go "$PR" 's/s.lo | (1<<uint(32-p.Bits()) - 1)/s.lo | (1<<uint(32-p.Bits()) - 2)/'
run i-subtract-keeps-head $I prefixes.go "$PR" 's/if cur.less(x.s) {/if false {/'
run i-subtract-cur-stuck $I prefixes.go "$PR" 's/cur = x.e.add1()/cur = x.e/'
run i-subtract-fully-covered $I prefixes.go "$PR" 's/if !x.e.less(r.e) {/if false {/'
run i-cidr6-size $I prefixes.go "$PR" 's/if m := end.sub(start).floorLog2Plus1(); m < k {/if m := end.sub(start).floorLog2Plus1(); m > k {/'
run i-exclude-merge-overlap $I prefixes.go "$PR" 's/(!out\[n-1\].e.less(r.s) ||/(false ||/'
run i-table-nil-matches $I prefixes.go "$PR" 's/if t == nil || match == nil {/if t == nil {/'

echo "survivors/bad=$survived"
