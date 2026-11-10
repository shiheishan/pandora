#!/bin/bash
# 误判回放 / 基础设施豁免（DEF-305/306）变异检查：每个变异体必须被测试杀死（出现 FAIL）。
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
run() { # name dir file regex sedexpr
  cd "$PANDORA_REPO/$2" || exit 97
  if [ ! -f "$3" ]; then echo "MISSING  $1 ($2/$3)"; survived=$((survived+1)); return; fi
  cp "$3" /tmp/mut.bak
  sed -i "$5" "$3"
  if cmp -s "$3" /tmp/mut.bak; then echo "$1: NO-CHANGE (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test . -count=1 -run "$4" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mut.bak "$3"
  case "$out" in *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;; *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;; esac
}

S=panel/internal/module/node/service
R='Exemption|SourcePrefix|DenyPrefixes|DomesticDatacenter|RecordsAuth|RecordsNothing|PurgeAuthSources|WidthCheck|UpsertAuthSource'
E=defense_exempt.go
P=defense_replay.go
run v4-min-bits-looser $S $E "$R" 's/exemptionV4MinBits = 16/exemptionV4MinBits = 8/'
run v6-min-bits-looser $S $E "$R" 's/exemptionV6MinBits = 48/exemptionV6MinBits = 32/'
run private-allowed $S $E "$R" 's/if !a.IsGlobalUnicast() || a.IsPrivate() {/if !a.IsGlobalUnicast() {/'
run overlap-only-contains $S $E "$R" 's/if i.Overlaps(p) {/if i.Contains(p.Addr()) {/'
run manual-overlap-only-contains $S $E "$R" 's/if m.Prefix.Overlaps(p) {/if m.Prefix.Contains(p.Addr()) {/'
run learned-overlap-only-contains $S $E "$R" 's/if l.Overlaps(p) {/if l.Contains(p.Addr()) {/'
run learned-includes-scanner $S $E "$R" 's/if r.Kind != string(ipintel.KindDatacenter) {/if false {/'
run learned-ttl-30d $S $E "$R" 's/DefenseLearnedExemptionTTL = 7 \* 24 \* time.Hour/DefenseLearnedExemptionTTL = 30 * 24 * time.Hour/'
run expired-manual-applies $S $E "$R" 's/ok \&\& ex.Active {/ok {/'
run active-ignores-expiry $S $E "$R" 's/r.ExpiresAt == nil || r.ExpiresAt.After(now)}/true}/'
run filter-keeps-hits $S $E "$R" 's/if src, why, hit := set.match(c); hit {/if src, why, hit := set.match(c); hit \&\& false {/'
run limit-off-by-one $S $E "$R" 's/active >= DefenseExemptionMax/active > DefenseExemptionMax/'
run limit-never-counts $S $E "$R" 's/active++/active += 0/'
run max-life-unbounded $S $E "$R" 's/t.After(now.Add(DefenseExemptionMaxLife))/t.After(now.Add(DefenseExemptionMaxLife*100))/'
run past-expiry-allowed $S $E "$R" 's/case !t.After(now):/case t.Before(now.Add(-1000 * time.Hour)):/'
run delete-audit-action-wrong $S $E "$R" 's/Action: ActionDefenseExemptionDelete,/Action: "x.y",/'
run create-audit-action-wrong $S $E "$R" 's/Action: ActionDefenseExemptionCreate,/Action: "x.y",/'
run note-not-trimmed $S $E "$R" 's/note := strings.TrimSpace(in.Note)/note := in.Note/'
run create-note-optional $S $E "$R" 's/if note == "" {/if false {/'
run create-note-not-in-audit $S $E "$R" 's/data := map\[string\]any{"prefix": row.Prefix, "reason": note}/data := map[string]any{"prefix": row.Prefix}/'
run delete-note-optional $S $E "$R" 's/reason, err := requireDefenseReason("撤销豁免", note)/reason, err := note, error(nil)/'
run delete-note-not-in-audit $S $E "$R" 's/"added_note": row.Note, "reason": reason}/"added_note": row.Note, "reason": reason[:0]}/'
run v6-key-not-64 $S $E "$R" 's/netip.PrefixFrom(a, 64).Masked()/netip.PrefixFrom(a, 128)/'
run created-by-dropped $S $E "$R" 's/by = \&id/_ = id/'
run infra-v6-not-listed $S $E "$R" 's/if p.Addr().Is6() {/if false {/'
run gate-min-days-boundary $S $P "$R" 's/rep.ObservedDays < DefenseReplayMinDays/rep.ObservedDays <= DefenseReplayMinDays/'
run gate-min-days-short $S $P "$R" 's/DefenseReplayMinDays = 30/DefenseReplayMinDays = 5/'
run gate-counts-learned $S $P "$R" 's/strict.learned = nil/_ = strict/'
run overseas-not-counted $S $P "$R" 's/r.Kind == string(ipintel.KindDatacenter) \&\& !r.Domestic/false/'
run foreign-scanner-as-domestic $S $P "$R" 's/if !r.Domestic {/if false {/'
run high-count-all $S $P "$R" 's/r.Confidence == string(ipintel.ConfHigh) {/true {/'
run conf-sort-inverted $S $P "$R" 's/return ah$/return !ah/'
run gate-ignores-uncovered $S $P "$R" 's/if rep.Uncovered > 0 {/if false {/'
run gate-ignores-no-observation $S $P "$R" 's/case rep.ObservedSince == nil:/case false:/'
run records-all-kinds $S $P "$R" 's/if c.Kind != ipintel.KindDatacenter \&\& c.Kind != ipintel.KindScanner {/if false {/'
run records-only-first-source $S $P "$R" 's/if seen\[key\] {/if len(seen) > 1 {/'
run retention-60d $S retention.go "$R" 's/DefenseAuthSourceRetentionDays = 30/DefenseAuthSourceRetentionDays = 60/'
run online-record-dropped $S online.go "$R" 's/s.recordAuthSources(ctx, kept)/_ = kept/'
run repo-hits-flat $S ../repo/defense_exempt.go "$R" 's/node_defense_auth_sources.hits + 1/node_defense_auth_sources.hits/'
run repo-class-not-refreshed $S ../repo/defense_exempt.go "$R" 's/SET kind = EXCLUDED.kind, confidence = EXCLUDED.confidence, domestic = EXCLUDED.domestic, asn = EXCLUDED.asn,/SET kind = EXCLUDED.kind, confidence = EXCLUDED.confidence, domestic = EXCLUDED.domestic, asn = node_defense_auth_sources.asn,/'
run repo-first-seen-overwritten $S ../repo/defense_exempt.go "$R" 's/last_seen = GREATEST(node_defense_auth_sources.last_seen, EXCLUDED.last_seen),/first_seen = EXCLUDED.first_seen, last_seen = GREATEST(node_defense_auth_sources.last_seen, EXCLUDED.last_seen),/'
run repo-dup-overwrites $S ../repo/defense_exempt.go "$R" 's/ON CONFLICT (prefix) DO NOTHING/ON CONFLICT (prefix) DO UPDATE SET note = EXCLUDED.note/'
echo "survivors/bad=$survived"
