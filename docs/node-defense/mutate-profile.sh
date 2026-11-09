#!/bin/bash
# 来源画像（DEF-303/304）变异检查：每个变异体必须被测试杀死（出现 FAIL）。
# 在 worktree 里跑：MUTATE_REPO=/mnt/c/.../worktrees/<名字> bash docs/node-defense/mutate-profile.sh
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
run() { # name dir file regex sedexpr
  cd "$REPO/$2" || exit 97
  cp "$3" /tmp/mut.bak
  sed -i "$5" "$3"
  if cmp -s "$3" /tmp/mut.bak; then echo "$1: NO-CHANGE (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test . -count=1 -run "$4" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mut.bak "$3"
  case "$out" in *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;; *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;; esac
}
P=panel/internal/pkg/defprofile
T='.'
run multi-port-points $P score.go "$T" 's/multiPortPoints *= 35/multiPortPoints = 5/'
run probe-points $P score.go "$T" 's/probePoints *= 10/probePoints = 0/'
run bruteforce-points $P score.go "$T" 's/bruteforcePoints *= 15/bruteforcePoints = 0/'
run variety-min $P score.go "$T" 's/varietyMin *= 3/varietyMin = 4/'
run level-seen-min $P score.go "$T" 's/levelSeenMin *= 3/levelSeenMin = 4/'
run round-clock-min $P score.go "$T" 's/roundClockMin *= 18/roundClockMin = 24/'
run inbound-spread-min $P score.go "$T" 's/inboundSpreadMin *= 5/inboundSpreadMin = 6/'
run node-auth-weaker $P score.go "$T" 's/nodeAuthPoints *= -60/nodeAuthPoints = -10/'
run panel-login-weaker $P score.go "$T" 's/panelLoginPoints *= -30/panelLoginPoints = -5/'
run panel-login-max-looser $P score.go "$T" 's/panelLoginMax *= 4/panelLoginMax = 10/'
run panel-login-zero-counts $P score.go "$T" 's/in.PanelAccounts >= 1 \&\&/in.PanelAccounts >= 0 \&\&/'
run scanner-points $P score.go "$T" 's/scannerPoints *= 30/scannerPoints = 0/'
run domestic-high $P score.go "$T" 's/domesticDCHigh *= 25/domesticDCHigh = 15/'
run domestic-medium $P score.go "$T" 's/domesticDCMedium *= 15/domesticDCMedium = 25/'
run overseas-high $P score.go "$T" 's/overseasDCHigh *= 10/overseasDCHigh = 0/'
run overseas-medium $P score.go "$T" 's/overseasDCMedium *= 5/overseasDCMedium = 0/'
run peak-high-threshold $P score.go "$T" 's/peakHighPerHour *= 1000/peakHighPerHour = 2000/'
run peak-mid-threshold $P score.go "$T" 's/peakMidPerHour *= 200/peakMidPerHour = 400/'
run peak-low-threshold $P score.go "$T" 's/peakLowPerHour *= 50/peakLowPerHour = 100/'
run streak-long-boundary $P score.go "$T" 's/f.Streak >= streakLong/f.Streak > streakLong/'
run streak-short-boundary $P score.go "$T" 's/f.Streak >= streakShort/f.Streak > streakShort/'
run days-long-boundary $P score.go "$T" 's/f.ActiveDays >= daysLong/f.ActiveDays > daysLong/'
run days-short-boundary $P score.go "$T" 's/f.ActiveDays >= daysShort/f.ActiveDays > daysShort/'
run servers-many-boundary $P score.go "$T" 's/f.Servers >= serversMany/f.Servers > serversMany/'
run servers-several-boundary $P score.go "$T" 's/f.Servers >= serversSeveral/f.Servers > serversSeveral/'
run score-not-clamped-top $P score.go "$T" 's/max(0, min(maxScore, total))/max(0, total)/'
run score-not-clamped-bottom $P score.go "$T" 's/max(0, min(maxScore, total))/min(maxScore, total)/'
run scanner-needs-high $P score.go "$T" 's/c.Kind == ipintel.KindScanner:/c.Kind == ipintel.KindScanner \&\& c.Confidence == ipintel.ConfMedium:/'
run domestic-ignored $P score.go "$T" 's/c.Kind == ipintel.KindDatacenter \&\& c.Domestic \&\& c.Confidence == ipintel.ConfHigh/c.Kind == ipintel.KindDatacenter \&\& c.Confidence == ipintel.ConfHigh/'
run streak-gap-allowed $P profile.go "$T" 's/hs-starts\[i-1\] == 3600/hs-starts[i-1] <= 7200/'
run streak-never-resets $P profile.go "$T" 's/\t\t\trun = 1/\t\t\trun++/'
run empty-hours-active $P profile.go "$T" 's/h.Count <= 0 \&\& !h.Authenticated/false/'
run auth-hours-ignored $P profile.go "$T" 's/if h.Authenticated {/if false {/'
run day-bucket-hour $P profile.go "$T" 's/h.Start.UTC().Truncate(24\*time.Hour).Unix()/h.Start.UTC().Truncate(time.Hour).Unix()/'
run servers-not-counted $P profile.go "$T" 's/servers\[h.Server\] = true/servers["x"] = true/'
run peak-uses-rows $P profile.go "$T" 's/perHour\[hs\] += h.Count/perHour[hs] = h.Count/'
run maxlevel-ignored $P profile.go "$T" 's/if h.MaxLevel > f.MaxLevel {/if false {/'
run band-severe-boundary $P profile.go "$T" 's/score >= 80/score > 80/'
run band-high-boundary $P profile.go "$T" 's/score >= 60/score > 60/'
run band-elevated-boundary $P profile.go "$T" 's/score >= 40/score > 40/'
run band-watch-boundary $P profile.go "$T" 's/score >= 20/score > 20/'
# B 批：凭据基数与 REALITY 子原因
run cred-rotate-min $P score.go "$T" 's/credRotateMin    = 8/credRotateMin    = 9/'
run cred-rotate-points $P score.go "$T" 's/credRotatePoints = 25/credRotatePoints = 20/'
run cred-stale-min $P score.go "$T" 's/credStaleMinEvents = 20/credStaleMinEvents = 21/'
run cred-stale-unknown-counts $P score.go "$T" 's/f.CredentialsMax == 1 \&\& f.AuthFailEvents/f.CredentialsMax <= 1 \&\& f.AuthFailEvents/'
run cred-stale-scores $P score.go "$T" 's/add("cred_stale", 0,/add("cred_stale", 5,/'
run creds-summed $P profile.go "$T" 's/f.CredentialsMax = max(f.CredentialsMax, h.DistinctCredentials)/f.CredentialsMax += h.DistinctCredentials/'
run auth-fail-events-ignored $P profile.go "$T" 's/f.AuthFailEvents += h.Count/f.AuthFailEvents += 0/'
run reality-version-ignored $P profile.go "$T" 's/case RealityDetailNotTLS, RealityDetailVersion:/case RealityDetailNotTLS:/'
run reality-any-scenario $P profile.go "$T" 's/case ScenarioRealityReject:/default:/'
run reality-not-tls-points $P score.go "$T" 's/realityNotTLSPoints = 10/realityNotTLSPoints = 0/'
run reality-sni-points $P score.go "$T" 's/realitySNIPoints    = 5/realitySNIPoints    = 0/'
S=panel/internal/module/node/service
R='ProfileSources|DefenseOverview'
run svc-v6-sent-to-audit $S defense_profile.go "$R" 's/if t.addr.Is4() {/if true {/'
run svc-cap-off $S defense_profile.go "$R" 's/len(targets) >= defenseProfileMaxSources/len(targets) >= defenseProfileMaxSources*10/'
run svc-suffix-not-stripped $S defense_profile.go "$R" 's#TrimSuffix(raw, "/64")#TrimSuffix(raw, "/65")#'
run svc-v6-not-masked $S defense_profile.go "$R" 's/a = netip.PrefixFrom(a, 64).Masked().Addr()/_ = a/'
run svc-window-short $S defense_profile.go "$R" 's/DefenseProfileWindowDays = 30/DefenseProfileWindowDays = 1/'
run svc-asked-never-true $S defense_profile.go "$R" 's/accounts, asked = m, true/accounts, asked = m, false/'
run svc-hours-error-ignored $S defense_profile.go "$R" 's/hoursBy\[r.Source\] = append(hoursBy\[r.Source\], /hoursBy["x"] = append(hoursBy["x"], /'
run svc-inbounds-ignored $S defense_profile.go "$R" 's#Inbounds: inbounds.key.#Inbounds: inbounds[key+"x"]#'
run overview-risk-dropped $S defense_overview.go "$R" 's/views\[i\].Risk = \&p/_ = p/'
run repo-hours-since $S ../repo/defense_profile.go "$R" 's/AND hour_start >= ?/AND hour_start >= now()/'
run repo-inbound-distinct $S ../repo/defense_profile.go "$R" 's/count(DISTINCT inbound)/count(inbound)/'
run svc-detail-dropped $S defense_profile.go "$R" 's/Detail: r.Detail, //'
run svc-creds-dropped $S defense_profile.go "$R" 's/DistinctCredentials: r.DistinctCredentials,//'
run repo-creds-summed $S ../repo/defense_profile.go "$R" 's/max(distinct_credentials)::bigint/sum(distinct_credentials)::bigint/'
run repo-inbound-window $S defense_profile.go "$R" 's/defenseInboundWindowDays = 3/defenseInboundWindowDays = 0/'
# B 批：总览排行
run overview-rank-by-events $S defense_overview.go "$R" 's/if a, b := score(views\[i\]), score(views\[j\]); a != b {/if a, b := score(views[i]), score(views[j]); false \&\& a != b {/'
run overview-high-open-counts-blocked $S defense_overview.go "$R" 's/if views\[i\].Rule == nil \&\& views\[i\].Risk != nil/if views[i].Risk != nil/'
run overview-rule-dropped $S defense_overview.go "$R" 's/views\[i\].Rule = \&DefenseSourceRuleView/_ = \&DefenseSourceRuleView/'
run repo-strangers-include-infra $S ../repo/defense.go "$R" 's/HAVING NOT bool_or(authenticated) AND NOT bool_or(infrastructure)/HAVING NOT bool_or(authenticated)/'
run repo-infra-counted-as-auth $S ../repo/defense.go "$R" 's/FILTER (WHERE auth AND NOT infra), 0)::bigint AS authenticated_events/FILTER (WHERE auth OR infra), 0)::bigint AS authenticated_events/'
run repo-inbound-top-asc $S ../repo/defense.go "$R" 's/ORDER BY events DESC, scenario LIMIT 1/ORDER BY events ASC, scenario LIMIT 1/'
run repo-inbound-strangers-all $S ../repo/defense.go "$R" 's/(count(\*) FILTER (WHERE NOT auth AND NOT infra))::bigint AS strangers/count(*)::bigint AS strangers/'
run repo-rule-counts-any-origin $S ../repo/defense_rules.go "$R" "s/FILTER (WHERE origin = 'auto' AND created_at >= ?)/FILTER (WHERE created_at >= ?)/"
run repo-pending-expired $S ../repo/defense_rules.go "$R" "s/WHERE status = 'pending' AND expires_at > ?/WHERE status = 'pending' AND expires_at > ? - interval '30 days'/"
# B 批：结论层（纯函数）
A='TestServerVerdict|TestDefenseAttention'
run attn-no-sort $S defense_attention.go "$A" 's/return severityRank(out.Items\[i\].Severity) < severityRank(out.Items\[j\].Severity)/return false/'
run attn-offline-ignored $S defense_attention.go "$A" 's/case now.Sub(r.ReportedAt) > alertFresh:/case false:/'
run attn-eff-revision-ignored $S defense_attention.go "$A" 's/wantRev = e.PushRevision/_ = e/'
run attn-tripped-after-breaker $S defense_attention.go "$A" 's/case r.Tripped:/case r.Tripped \&\& r.BreakerTrips == 0:/'
run attn-pending-target $S defense_attention.go "$A" 's/case VerdictSettingsPending, VerdictSettingsUnknown:/case VerdictSettingsUnknown:/'
run attn-surge-dropped $S defense_attention.go "$A" 's/if a, ok := surgeAlert(in.Hours, in.Now); ok {/if a, ok := surgeAlert(in.Hours, in.Now); false \&\& ok {/'
run attn-high-risk-dropped $S defense_attention.go "$A" 's/if out.HighRiskOpen > 0 {/if false {/'
echo "survivors/bad=$survived"
