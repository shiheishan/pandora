#!/bin/bash
# 节点防御告警（DEF-702）变异检查：告警判定（node/service/defense_alerts.go）、告警投递（notify 的 admin_defense.go）、
# 定时任务（node/task）。判定是纯函数，投递与落库要连库（wsl-dev.sh 里的 pandora 集群）。
# 用法：bash mutate-alerts.sh [名字过滤]
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
FILTER="${1:-}"
run() { # name file(相对仓库根) pkgdir(相对仓库根) regex sed-expr
  [ -n "$FILTER" ] && [[ "$1" != *$FILTER* ]] && return
  cd "$PANDORA_REPO" || exit 97
  if [ ! -f "$2" ]; then echo "MISSING  $1 ($2)"; survived=$((survived+1)); return; fi
  cp "$2" /tmp/mutal.bak
  sed -i "$5" "$2"
  if cmp -s "$2" /tmp/mutal.bak; then echo "NO-CHANGE $1 (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(cd "$3" && go test . -count=1 -run "$4" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mutal.bak "$2"
  case "$out" in
    *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;;
    *"build failed"*) echo "BADBUILD $1 => $out"; survived=$((survived+1)) ;;
    *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;;
  esac
}

S=panel/internal/module/security/service
A=$S/defense_alerts.go
AR='^(TestDefenseAlert|TestSurge|TestEvaluateDefenseAlerts)'
run a-fresh $A $S "$AR" 's#now.Sub(r.ReportedAt) > alertFresh#now.Sub(r.ReportedAt) >= alertFresh#'
run a-fresh-loose $A $S "$AR" 's#now.Sub(r.ReportedAt) > alertFresh#now.Sub(r.ReportedAt) > alertFresh+time.Minute#'
run a-breaker-zero $A $S "$AR" 's#if r.BreakerTrips > 0 {#if r.BreakerTrips >= 0 {#'
run a-breaker-key $A $S "$AR" 's#"breaker:" + day,#"breaker:" + day + ":x",#'
run a-rejected-breaker $A $S "$AR" 's#if r.RulesRejected-r.BreakerTrips > 0 {#if r.RulesRejected > 0 {#'
run a-rejected-key $A $S "$AR" 's#"rejected:" + day,#"rejected:" + day + ":x",#'
run a-tripped $A $S "$AR" 's#if r.Tripped {#if false {#'
run a-tripped-key $A $S "$AR" 's#"tripped:" + day#"tripped"#'
run a-day $A $S "$AR" 's#day := now.UTC().Format("20060102")#day := "x"#'
run a-names-max $A $S "$AR" 's#if i < alertNamesMax {#if i <= alertNamesMax {#'
run a-label-single $A $S "$AR" 's#if len(rows) == 1 {#if len(rows) == 2 {#'
run a-total $A $S "$AR" 's#total += n#total += 0#'
run a-peak $A $S "$AR" 's#if n > peak {#if n < peak {#'
run a-server-name $A $S "$AR" 's#return rows\[0\].ServerName#return ""#'
run a-advice $A $S "$AR" '/Title:  "断路器触发/,/^		}/ s#不要靠关节点上的开关绕过#绕过#'
run a-order $A $S "$AR" 's#for _, r := range rows {#for i := len(rows) - 1; i >= 0; i-- { r := rows[i]#'
run a-surge-min $A $S "$AR" 's#lastEvents < surgeMinEvents#lastEvents <= surgeMinEvents#'
run a-surge-min-loose $A $S "$AR" 's#lastEvents < surgeMinEvents#lastEvents < surgeMinEvents-1#'
run a-surge-factor $A $S "$AR" 's#avg\*surgeFactor#avg*(surgeFactor-1)#'
run a-surge-factor-ge $A $S "$AR" 's#float64(lastEvents) < avg\*surgeFactor#float64(lastEvents) <= avg*surgeFactor#'
run a-surge-history $A $S "$AR" 's#history < surgeMinHistory#history < 0#'
run a-surge-history-edge $A $S "$AR" 's#history < surgeMinHistory#history <= surgeMinHistory#'
run a-surge-window $A $S "$AR" 's#!hs.Before(last.Add(-24\*time.Hour))#!hs.Before(last.Add(-25*time.Hour))#'
run a-surge-window-closed $A $S "$AR" 's#!hs.Before(last.Add(-24\*time.Hour))#hs.After(last.Add(-24*time.Hour))#'
run a-surge-last $A $S "$AR" 's#case hs.Equal(last):#case hs.After(last):#'
run a-surge-key $A $S "$AR" 's#"surge:" + strconv.FormatInt(last.Unix(), 10)#"surge:" + strconv.FormatInt(0, 10)#'
run a-surge-zero $A $S "$AR" 's#if avg > 0 \&\& float64(lastEvents) < avg\*surgeFactor {#if avg > 0 \&\& float64(lastEvents) < 0 {#'
run a-surge-server $A $S "$AR" 's#Server: "全部节点",#Server: "",#'
run a-no-sender $A $S "$AR" 's#if s.alerts == nil {#if false {#'
run a-result-raised $A $S "$AR" 's#res.Raised = len(alerts)#res.Raised = 0#'
run a-result-sent $A $S "$AR" 's#res.Sent++#res.Sent += 0#'
run a-first-error $A $S "$AR" 's#if first == nil {#if false {#'

# notify 投递
M=panel/internal/module/notify/service
run n-key $M/admin_defense.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#Key: "defense:" + in.Key#Key: in.Key#'
run n-key-len $M/admin_defense.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#len(in.Key) > defenseAlertKeyMax#len(in.Key) > defenseAlertKeyMax+10#'
run n-title-empty $M/admin_defense.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#strings.TrimSpace(in.Title) == ""#false#'
run n-title-max $M/admin_defense.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#clipRunes(in.Title, defenseAlertTitleMax)#clipRunes(in.Title, defenseAlertTitleMax+1)#'
run n-detail-max $M/admin_defense.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#clipRunes(in.Detail, defenseAlertDetailMax)#clipRunes(in.Detail, defenseAlertDetailMax+1)#'
run n-server-max $M/admin_defense.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#clipRunes(in.Server, defenseAlertServerMax)#clipRunes(in.Server, 1000)#'
run n-advice-max $M/admin_defense.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#clipRunes(in.Advice, defenseAlertAdviceMax)#in.Advice#'
run n-clip-edge $M/admin_defense.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#if utf8.RuneCountInString(s) <= max {#if utf8.RuneCountInString(s) < max {#'
run n-clip-trim $M/admin_defense.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#s = strings.TrimSpace(s)#_ = s#'
run n-clip-ellipsis $M/admin_defense.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#return string(r\[:max-1\]) + "…"#return string(r[:max-1])#'
run n-clip-compat $M/admin_defense.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#return string(r\[:max-1\]) + "…"#return string(r[:max]) + "…"#'
run n-switch $M/admin_defense.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#ok = on$#ok = on || true#'
run n-about $M/admin_notice.go $M '^(TestNotifyAdminsDefense|TestNotifyAdminsIntegrity)' 's#n.Code != TemplateAdminIntegrityAlert \&\& n.Code != TemplateAdminDefenseAlert#n.Code != TemplateAdminIntegrityAlert#'
run n-template-allowed $M/registry.go $M '^(TestNotifyAdminsDefense|TestClipRunes)' 's#Allowed:     \[\]string{"title", "server", "detail", "advice"}#Allowed:     []string{"title", "server", "detail"}#'

# 定时任务
T=panel/internal/module/security/task
run t-period $T/task.go $T '^(TestDefenseAlerts|TestPeriodicSchedule)' 's#Type:     TypeDefenseAlerts,#Type:     TypeCrowdSecSync,#'
run t-timeout $T/task.go $T '^(TestDefenseAlerts|TestPeriodicSchedule)' '/Type:     TypeDefenseAlerts,/{n;n;n;n;s#asynq.Timeout(1 \* time.Minute)#asynq.Timeout(2 * time.Minute)#}'
run t-wrap $T/task.go $T '^(TestDefenseAlerts|TestPeriodicSchedule)' 's#return fmt.Errorf("节点防御告警评估: %w", err)#return nil#'
run t-handler $T/task.go $T '^(TestDefenseAlerts|TestPeriodicSchedule)' 's#^\tmux.HandleFunc(TypeDefenseAlerts, m.defenseAlerts)$#\t_ = m.defenseAlerts#'
echo "survivors/bad: $survived"
