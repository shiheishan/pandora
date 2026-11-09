#!/bin/bash
# 外部情报灰名单（DEF-602）变异检查：线格式与匹配表（nodeapi/defrules 的 Grey 操作）、节点执行（kernel/defense_grey.go）、
# CrowdSec 客户端与映射（panel pkg/crowdsec）、面板配置校验 / 收集 / 编译（node/service/defense_greylist.go）。
# 每个变异体必须被测试杀死。面板服务层的测试要连库（wsl-dev.sh 里的 pandora 集群）。
# 有意不放的等价变异：编译输入里「策略关着就不收集候选」只省一次名单查询，后面的编译与哈希各自还有一道关着的判断，结果相同；
# CrowdSec 集合的键里去掉 scope，因为同一个值只可能对一种 scope 合法，不会撞键。
# 用法：bash mutate-greylist.sh [名字过滤]
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
FILTER="${1:-}"
run() { # name file(相对仓库根) pkgdir(相对仓库根) regex sed-expr
  [ -n "$FILTER" ] && [[ "$1" != *$FILTER* ]] && return
  cd "$PANDORA_REPO" || exit 97
  if [ ! -f "$2" ]; then echo "MISSING  $1 ($2)"; survived=$((survived+1)); return; fi
  cp "$2" /tmp/mutgrey.bak
  sed -i "$5" "$2"
  if cmp -s "$2" /tmp/mutgrey.bak; then echo "NO-CHANGE $1 (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(cd "$3" && go test . -count=1 -run "$4" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mutgrey.bak "$2"
  case "$out" in
    *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;;
    *"build failed"*) echo "BADBUILD $1 => $out"; survived=$((survived+1)) ;;
    *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;;
  esac
}

# nodeapi/defrules：线格式与匹配表
D=nodeapi/defrules
run f-level-l4 $D/format.go $D '^Test' 's#if r.Level != LevelDegrade \&\& r.Level != LevelTarpit {#if r.Level != LevelDegrade \&\& r.Level != LevelTarpit \&\& r.Level != 4 {#'
run f-level-l1 $D/format.go $D '^Test' 's#if r.Level != LevelDegrade \&\& r.Level != LevelTarpit {#if r.Level != LevelDegrade \&\& r.Level != LevelTarpit \&\& r.Level != 1 {#'
run f-level-no-l3 $D/format.go $D '^Test' 's#if r.Level != LevelDegrade \&\& r.Level != LevelTarpit {#if r.Level != LevelDegrade {#'
run f-ttl-max $D/format.go $D '^Test' 's#r.TTL > MaxGreyTTL#r.TTL > MaxGreyTTL+time.Second#'
run f-ttl-min $D/format.go $D '^Test' 's#r.TTL < MinTTL || r.TTL > MaxGreyTTL#r.TTL < MinTTL-time.Second || r.TTL > MaxGreyTTL#'
run f-ttl-subsecond $D/format.go $D '^Test' '/case Grey:/,/case Remove:/ s#r.TTL%time.Second != 0#false#'
run f-encode-addr $D/format.go $D '^Test' 's#^\t\tif r.Op != Remove {$#\t\tif r.Op == Deny {#'
run f-addrlen $D/format.go $D '^Test' 's#if r.Op != Remove \&\& r.Prefix.Addr().Is6() {#if r.Op == Deny \&\& r.Prefix.Addr().Is6() {#'
run t-isgrey-no-l3 $D/table.go $D '^Test' 's#level == LevelDegrade || level == LevelTarpit#level == LevelDegrade#'
run t-isgrey-no-l2 $D/table.go $D '^Test' 's#level == LevelDegrade || level == LevelTarpit#level == LevelTarpit#'
run t-isgrey-l4 $D/table.go $D '^Test' 's#level == LevelDegrade || level == LevelTarpit#level == LevelDegrade || level == LevelTarpit || level == LevelTemp#'
run t-entries-grey $D/table.go $D '^Test' 's#now.Before(e.Deadline) \&\& !isGreyLevel(e.Level)#now.Before(e.Deadline)#'
run t-apply-op $D/table.go $D '^Test' 's#case Deny, Grey:#case Deny:#'
run t-grey-store $D/table.go $D '^Test' 's#t.grey.Store(greyCand)#_ = greyCand#'
run t-split-swap $D/table.go $D '^Test' 's#if isGreyLevel(e.Level) {#if !isGreyLevel(e.Level) {#'
run t-grey-empty-nil $D/table.go $D '^Test' '/func (t \*Table) Grey() \*Set {/,/^}/ s#return \&Set{}#return nil#'

# pdnd/kernel：节点执行
K=pdnd/kernel
KG='^(TestGreylist|TestGreyBundle|TestGreyStats|TestSeedFloor)'
run k-outrank $K/defense_grey.go $K "$KG" 's#(!hit || ruleOutranks(m, best))#(!hit)#'
run k-guard-active $K/defense_grey.go $K "$KG" 's# || !defaultSourceGuard.active(cfg)##'
run k-level-off $K/defense_grey.go $K "$KG" 's#cfg.effective(int(best.Level)) == DefenseOff || ##'
run k-never-blocked $K/defense_grey.go $K "$KG" 's# || neverBlocked(addr, cfg)##'
run k-observe $K/defense_grey.go $K "$KG" 's#if best.Reason\&defrules.ReasonObserve != 0 {#if false {#'
run k-observe-count $K/defense_grey.go $K "$KG" 's#wouldGrey.Add(1)#wouldGrey.Add(0)#'
run k-applied-count $K/defense_grey.go $K "$KG" 's#greyApplied.Add(1)#greyApplied.Add(2)#'
run k-applied-gated $K/defense_grey.go $K "$KG" 's#if defaultSourceGuard.seedFloor(addr, best.Level) {#if true {#'
run k-floor-l2 $K/defense_grey.go $K "$KG" 's#floor = sourceDegradeFails#floor = sourceTarpitScore#'
run k-floor-l3 $K/defense_grey.go $K "$KG" 's#floor = sourceTarpitScore#floor = sourceDegradeFails#'
run k-floor-default $K/defense_grey.go $K "$KG" '/switch level {/,/^\t}/ s#return false#floor = sourceTarpitScore#'
run k-floor-good $K/defense_grey.go $K "$KG" 's#e.good(now) || e.score >= floor#e.score >= floor#'
run k-floor-ge $K/defense_grey.go $K "$KG" 's#e.score >= floor#e.score > floor#'
run k-floor-ignore-score $K/defense_grey.go $K "$KG" 's#e.good(now) || e.score >= floor#e.good(now)#'
run k-score-at $K/defense_grey.go $K "$KG" 's#e.score, e.scoreAt = floor, now#e.score = floor#'
run k-peak $K/defense_grey.go $K "$KG" 's#if lvl >= e.peak || now.Sub(e.peakAt) >= sourceMinDwell {#if false {#'
run k-recover $K/defense_grey.go $K "$KG" 's#changed = false#changed = true#'
run k-fault-hook $K/defense_grey.go $K "$KG" 's#if g.faultHook != nil {#if false {#'
run k-wired $K/defense_rules.go $K "$KG" 's#^\tgreylistBySourceRules(addr, \*tabs, cfg, now)$#\t_ = tabs#'
run k-deny-first $K/defense_rules.go $K "$KG" 's#if denyByRuleTables(addr, \*tabs, cfg, now) {#if false {#'

# panel pkg/crowdsec：映射、客户端、集合
C=panel/internal/pkg/crowdsec
CR='^Test'
run c-simulated $C/crowdsec.go $C "$CR" 's#if d.Simulated {#if false {#'
run c-scope-ip-only $C/crowdsec.go $C "$CR" 's#scope != "ip" \&\& scope != "range"#scope != "ip"#'
run c-scope-range-only $C/crowdsec.go $C "$CR" 's#scope != "ip" \&\& scope != "range"#scope != "range"#'
run c-scope-case $C/crowdsec.go $C "$CR" 's#scope := strings.ToLower(d.Scope)#scope := d.Scope#'
run c-wide4 $C/crowdsec.go $C "$CR" 's#p.Bits() < minBits4#p.Bits() <= minBits4#'
run c-wide4-loose $C/crowdsec.go $C "$CR" 's#p.Bits() < minBits4#p.Bits() < minBits4-1#'
run c-wide6 $C/crowdsec.go $C "$CR" 's#p.Bits() < minBits6#p.Bits() <= minBits6#'
run c-wide6-loose $C/crowdsec.go $C "$CR" 's#p.Bits() < minBits6#p.Bits() < minBits6-1#'
run c-wide-no4 $C/crowdsec.go $C "$CR" 's#p.Addr().Is4() \&\& p.Bits() < minBits4 || ##'
run c-wide-no6 $C/crowdsec.go $C "$CR" 's# || p.Addr().Is6() \&\& p.Bits() < minBits6##'
run c-dur-min $C/crowdsec.go $C "$CR" 's#dur < MinRemaining#dur <= MinRemaining#'
run c-dur-min-loose $C/crowdsec.go $C "$CR" 's#dur < MinRemaining#dur < MinRemaining-time.Second#'
run c-dur-cap $C/crowdsec.go $C "$CR" 's#if dur > MaxRemaining {#if false {#'
run c-dur-cap-strict $C/crowdsec.go $C "$CR" 's#if dur > MaxRemaining {#if dur >= MaxRemaining+time.Hour {#'
run c-until $C/crowdsec.go $C "$CR" 's#Until: now.Add(dur)#Until: now.Add(dur + time.Second)#'
run c-unmap-ip $C/crowdsec.go $C "$CR" 's#a = a.Unmap().WithZone("")#a = a.WithZone("")#'
run c-4in6-bits $C/crowdsec.go $C "$CR" 's#bits -= 96#bits -= 95#'
run c-4in6-keep-bits $C/crowdsec.go $C "$CR" 's#bits -= 96 // #_ = bits // #'
run c-masked $C/crowdsec.go $C "$CR" 's#.Masked()$#\t#' 
run c-type-ban $C/crowdsec.go $C "$CR" 's#strings.EqualFold(d.Type, "ban")#true#'
run c-type-case $C/crowdsec.go $C "$CR" 's#strings.EqualFold(d.Type, "ban")#d.Type == "ban"#'
run c-scenario-case $C/crowdsec.go $C "$CR" 's#s := strings.ToLower(d.Scenario)#s := d.Scenario#'
run c-word-scan $C/crowdsec.go $C "$CR" 's#"scan", "prob", "crawl", "enumerat"#"prob", "crawl", "enumerat"#'
run c-word-prob $C/crowdsec.go $C "$CR" 's#"scan", "prob", "crawl", "enumerat"#"scan", "crawl", "enumerat"#'
run c-word-crawl $C/crowdsec.go $C "$CR" 's#"scan", "prob", "crawl", "enumerat"#"scan", "prob", "enumerat"#'
run c-word-enum $C/crowdsec.go $C "$CR" 's#"scan", "prob", "crawl", "enumerat"#"scan", "prob", "crawl"#'
run c-level-default $C/crowdsec.go $C "$CR" '/^func levelFor/,/^}/ s#return LevelDegrade#return LevelTarpit#'
run s-startup-keeps $C/crowdsec.go $C "$CR" 's#if s.m == nil || startup {#if s.m == nil {#'
run s-delete $C/crowdsec.go $C "$CR" 's#delete(s.m, k)#_ = k#'
run s-removed-count $C/crowdsec.go $C "$CR" 's#res.Removed++#res.Removed += 0#'
run s-cap $C/crowdsec.go $C "$CR" 's#len(s.m) >= MaxStoredGrey#len(s.m) > MaxStoredGrey#'
run s-cap-existing $C/crowdsec.go $C "$CR" 's#; !exists \&\& len(s.m)#; exists \&\& len(s.m)#'
run s-dropped $C/crowdsec.go $C "$CR" 's#s.dropped += res.Dropped#s.dropped += 0#'
run s-synced $C/crowdsec.go $C "$CR" 's#s.synced = now#s.synced = time.Time{}#'
run s-active-min $C/crowdsec.go $C "$CR" 's#g.Until.Sub(now) < MinRemaining#g.Until.Sub(now) <= MinRemaining#'
run s-active-min-loose $C/crowdsec.go $C "$CR" 's#g.Until.Sub(now) < MinRemaining#g.Until.Sub(now) < 0#'
run s-merge-level $C/crowdsec.go $C "$CR" 's#g.Level > old.Level#g.Level < old.Level#'
run s-merge-until $C/crowdsec.go $C "$CR" 's#g.Until.After(old.Until)#g.Until.Before(old.Until)#'
run s-sort-addr $C/crowdsec.go $C "$CR" 's#return c < 0#return c > 0#'
run s-sort-bits $C/crowdsec.go $C "$CR" 's#return a.Bits() < b.Bits()#return a.Bits() > b.Bits()#'
run s-status $C/crowdsec.go $C "$CR" 's#Entries: len(s.m)#Entries: 0#'
run n-key-empty $C/crowdsec.go $C "$CR" 's#if apiKey == "" || len(apiKey)#if len(apiKey)#'
run n-key-len $C/crowdsec.go $C "$CR" 's#len(apiKey) > 256#len(apiKey) > 257#'
run n-key-space $C/crowdsec.go $C "$CR" 's#strings.ContainsAny(apiKey, " \\t\\r\\n\\x00")#false#'
run n-user $C/crowdsec.go $C "$CR" 's# || u.User != nil##'
run n-query $C/crowdsec.go $C "$CR" 's# || u.RawQuery != ""##'
run n-fragment $C/crowdsec.go $C "$CR" 's# || u.Fragment != ""##'
run n-host $C/crowdsec.go $C "$CR" 's# || u.Host == ""##'
run n-scheme $C/crowdsec.go $C "$CR" 's#(u.Scheme != "http" \&\& u.Scheme != "https")#(u.Scheme == "")#'
run n-trim $C/crowdsec.go $C "$CR" 's#u.Path = strings.TrimRight(u.Path, "/")#_ = u.Path#'
run n-trim-space $C/crowdsec.go $C "$CR" 's#baseURL = strings.TrimSpace(baseURL)#_ = baseURL#'
run x-startup $C/crowdsec.go $C "$CR" 's#q.Set("startup", fmt.Sprint(startup))#q.Set("startup", "true")#'
run x-scopes $C/crowdsec.go $C "$CR" 's#q.Set("scopes", "ip,range")#q.Set("scopes", "ip")#'
run x-header $C/crowdsec.go $C "$CR" '/req.Header.Set("X-Api-Key", c.key)/d'
run x-status $C/crowdsec.go $C "$CR" 's#resp.StatusCode != http.StatusOK#resp.StatusCode >= 500#'
run x-body-limit $C/crowdsec.go $C "$CR" 's#MaxBodyBytes+1#MaxBodyBytes#'
run x-body-over $C/crowdsec.go $C "$CR" 's#int64(len(body)) > MaxBodyBytes#int64(len(body)) >= MaxBodyBytes#'
run x-items $C/crowdsec.go $C "$CR" 's#len(st.New)+len(st.Deleted) > MaxStreamItems#len(st.New)+len(st.Deleted) >= MaxStreamItems#'
run x-items-new-only $C/crowdsec.go $C "$CR" 's#len(st.New)+len(st.Deleted) > MaxStreamItems#len(st.New) > MaxStreamItems#'
run x-scrub $C/crowdsec.go $C "$CR" 's#strings.ReplaceAll(err.Error(), key, "\*\*\*")#err.Error()#'
run x-json $C/crowdsec.go $C "$CR" 's#return Stream{}, fmt.Errorf("%w: 不是合法的 JSON", ErrBadResponse)#return st, nil#'

# panel 服务层：配置校验、收集、编译（要连库）
S=panel/internal/module/node/service
SG='^(TestGreylist|TestGreyCandidates|TestCompileGrey|TestUseGreylist|TestSyncCrowdSec)'
G=$S/defense_greylist.go
run v-lists-max $G $S "$SG" 's#len(c.Lists) > greyMaxLists#len(c.Lists) >= greyMaxLists#'
run v-name $G $S "$SG" 's#if !greyNameRE.MatchString(l.Name) {#if false {#'
run v-dup $G $S "$SG" 's#if seen\[l.Name\] {#if false {#'
run v-level-l4 $G $S "$SG" 's#l.Level != defrules.LevelDegrade \&\& l.Level != defrules.LevelTarpit {#l.Level != defrules.LevelDegrade \&\& l.Level != defrules.LevelTarpit \&\& l.Level != 4 {#'
run v-level-no-l3 $G $S "$SG" 's#l.Level != defrules.LevelDegrade \&\& l.Level != defrules.LevelTarpit {#l.Level != defrules.LevelDegrade {#'
run v-https $G $S "$SG" 's#!strings.HasPrefix(l.URL, "https://") || ##'
run v-url-len $G $S "$SG" 's#len(l.URL) > 512#len(l.URL) > 513#'
run v-url-space $G $S "$SG" 's# || strings.ContainsAny(l.URL, " \\t\\r\\n")##'
run v-crowdsec-pair $G $S "$SG" 's#(c.CrowdSecURL == "") != (c.CrowdSecKey == "")#false#'
run u-prefix $G $S "$SG" 's#Name: "grey_" + l.Name#Name: l.Name#'
run u-grey-level $G $S "$SG" 's#Grey: uint8(l.Level)#Grey: 0#'
run u-min-rows $G $S "$SG" 's#MinRows: greyListMinRows, MaxShrink: greyListMaxShrink, Grey: uint8(l.Level)#MinRows: 0, MaxShrink: greyListMaxShrink, Grey: uint8(l.Level)#'
run u-restart $G $S "$SG" 's#s.grey.client, s.grey.started = client, false#s.grey.client = client#'
run y-resync $G $S "$SG" 's#!s.grey.started || s.now().Sub(s.grey.fullAt) >= crowdsecFullResync#!s.grey.started#'
run y-resync-never $G $S "$SG" 's#!s.grey.started || s.now().Sub(s.grey.fullAt) >= crowdsecFullResync#s.grey.fullAt.IsZero()#'
run y-error-restart $G $S "$SG" 's#^\t\ts.grey.started = false$#\t\t_ = now#'
run y-error-keep $G $S "$SG" 's#s.grey.lastErr, s.grey.lastErrAt = strings.ToValidUTF8(err.Error(), ""), now#_ = now#'
run y-full-at $G $S "$SG" '/^	if startup {$/,/^	}/ s#s.grey.fullAt = now#_ = now#'
run y-changed $G $S "$SG" 's#return res.Added+res.Removed > 0 || startup, nil#return res.Added > 0 || startup, nil#'
run y-changed-startup $G $S "$SG" 's#return res.Added+res.Removed > 0 || startup, nil#return res.Added+res.Removed > 0, nil#'
run y-nil-client $G $S "$SG" 's#^\tif client == nil {$#\tif false {#'
run y-ok-clears $G $S "$SG" 's#s.grey.started, s.grey.lastOK, s.grey.lastErr = true, now, ""#s.grey.started, s.grey.lastOK = true, now#'
run w-floor-v4 $G $S "$SG" 's#p.Bits() < greyV4Min#p.Bits() <= greyV4Min#'
run w-floor-v4-loose $G $S "$SG" 's#p.Bits() < greyV4Min#p.Bits() < greyV4Min-1#'
run w-floor-v6 $G $S "$SG" 's#p.Bits() < greyV6Min#p.Bits() <= greyV6Min#'
run w-floor-v6-loose $G $S "$SG" 's#p.Bits() < greyV6Min#p.Bits() < greyV6Min-1#'
run w-private $G $S "$SG" 's#if !a.IsGlobalUnicast() || a.IsPrivate() {#if false {#'
run w-private-count $G $S "$SG" 's#return true // 内网#return false // 内网#'
run w-private-only-global $G $S "$SG" 's#!a.IsGlobalUnicast() || a.IsPrivate()#a.IsPrivate()#'
run w-best-level $G $S "$SG" 's#!ok || level > old.level#!ok || level < old.level#'
run w-order $G $S "$SG" 's#if _, ok := order\[p\]; !ok {#if false {#'
run w-skip-non-grey $G $S "$SG" 's#if src.Grey == 0 {#if false {#'
run w-nil-set $G $S "$SG" 's#if set == nil {#if false {#'
run w-toowide-note $G $S "$SG" 's#if tooWide > 0 {#if false {#'
run w-sort-level $G $S "$SG" 's#return a.level > b.level#return a.level < b.level#'
run w-sort-order $G $S "$SG" 's#return oa < ob#return oa > ob#'
run w-cap $G $S "$SG" 's#len(out) > greyMaxRules#len(out) >= greyMaxRules#'
run w-cap-slice $G $S "$SG" 's#out = out\[:greyMaxRules\]#out = out[:greyMaxRules-1]#'
run w-cap-note $G $S "$SG" 's#"灰名单共 %d 条，超过单包上限 %d，已按级别与名单顺序截断"#"x %d %d"#'
run w-final-sort $G $S "$SG" 's#return a.Addr().Less(b.Addr())#return b.Addr().Less(a.Addr())#'
run w-final-bits $G $S "$SG" '/重排，规则 id/,/return out, notes/ s#return a.Bits() < b.Bits()#return a.Bits() > b.Bits()#'
run z-mode-off $G $S "$SG" 's#in.greyMode == DefenseModeOff || len(in.grey) == 0#len(in.grey) == 0#'
run z-empty $G $S "$SG" 's#in.greyMode == DefenseModeOff || len(in.grey) == 0#in.greyMode == DefenseModeOff#'
run z-exempt-error $G $S "$SG" 's#return fmt.Errorf("读豁免失败，放弃本次编译: %w", err)#return nil#'
run z-skipped $G $S "$SG" 's#out.skipped += len(dropped)#out.skipped += 0#'
run z-kept $G $S "$SG" 's#if !keptSet\[c.prefix\] {#if false {#'
run z-monitor $G $S "$SG" 's#in.greyMode == DefenseModeMonitor#in.greyMode != DefenseModeMonitor#'
run z-monitor-always $G $S "$SG" 's#if in.greyMode == DefenseModeMonitor {#if true {#'
run z-ttl $G $S "$SG" 's#TTL: greyRuleTTL#TTL: greyRuleTTL * 2#'
run z-id $G $S "$SG" 's#ID: greyRuleIDBase + uint64(n)#ID: uint64(n)#'
run z-op $G $S "$SG" 's#Op: defrules.Grey, Level: c.level#Op: defrules.Deny, Level: c.level#'
run z-count $G $S "$SG" 's#out.grey = n#out.grey = 0#'
run g-status-filter $G $S "$SG" 's#if grey\[v.Name\] {#if true {#'
run g-status-configured $G $S "$SG" 's#out.CrowdSecConfigured = s.grey.client != nil#out.CrowdSecConfigured = true#'
run g-status-synced $G $S "$SG" 's#if !s.grey.lastOK.IsZero() {#if false {#'
run p-update $G $S "$SG" 's#s.updateDefensePolicy(ctx, PolicyGreylist, mode, note)#s.updateDefensePolicy(ctx, PolicyCNDatacenter, mode, note)#'

# 编译接入与名单
run e-hash $S/defense_compile.go $S "$SG" 's#w("grey:" + in.greyMode)#_ = in#'
run e-hash-rows $S/defense_compile.go $S "$SG" 's#w(c.prefix.String() + "|" + strconv.Itoa(int(c.level)) + "|" + strconv.Itoa(int(c.reason)))#w(c.prefix.String())#'
run e-notes $S/defense_compile.go $S "$SG" 's#out.notes = append(out.notes, in.greyNote...)#_ = in.greyNote#'
run l-list-hits $S/ip_lists.go $S "$SG" 's#src.Grey != 0 || !s.ipListSet#!s.ipListSet#'
run l-extra $S/ip_lists.go $S "$SG" 's#if len(r.extra) > 0 {#if false {#'

# 计数上报与规则页（DEF-701）：节点 → 面板 → DTO
run q-kernel-applied pdnd/kernel/defense_report.go pdnd/kernel '^TestStatsCarryRuleState' 's#GreyApplied:     greyApplied.Load()#GreyApplied:     wouldGrey.Load()#'
run q-kernel-would pdnd/kernel/defense_report.go pdnd/kernel '^TestStatsCarryRuleState' 's#WouldGrey:       wouldGrey.Load()#WouldGrey:       greyApplied.Load()#'
run q-node-applied pdnd/node/defense_report.go pdnd/node '^TestStatsToProto' 's#GreyApplied:     st.GreyApplied#GreyApplied:     st.WouldGrey#'
run q-node-would pdnd/node/defense_report.go pdnd/node '^TestStatsToProto' 's#WouldGrey:       st.WouldGrey#WouldGrey:       st.GreyApplied#'
run q-ingest-swap $S/defense.go $S '^TestGreyCountersRoundTripPG' 's#GreyApplied: clampI64(st.GreyApplied), WouldGrey: clampI64(st.WouldGrey)#GreyApplied: clampI64(st.WouldGrey), WouldGrey: clampI64(st.GreyApplied)#'
run q-view-swap $S/defense_rules_view.go $S '^TestGreyCountersRoundTripPG' 's#GreyApplied: r.GreyApplied, WouldGrey: r.WouldGrey#GreyApplied: r.WouldGrey, WouldGrey: r.GreyApplied#'
run q-view-greylist $S/defense_rules_view.go $S '^TestGreyCountersRoundTripPG' 's#if out.Greylist, err = s.GreylistStatus(ctx); err != nil {#if false {#'
H=panel/internal/module/node/handler
run q-dto-count $H/defense_rules.go $H '^TestDefenseRulesOverviewShape' 's#max(0, b.Rules-b.Manual-b.Auto-b.Policy)#max(0, b.Rules-b.Manual-b.Auto)#'
run q-dto-negative $H/defense_rules.go $H '^TestDefenseRulesOverviewShape' 's#max(0, b.Rules-b.Manual-b.Auto-b.Policy)#b.Rules-b.Manual-b.Auto-b.Policy#'
run q-dto-mode-default $H/defense_rules.go $H '^TestDefenseRulesOverviewShape' 's#if out.Mode == "" {#if false {#'
run q-dto-utc $H/defense_rules.go $H '^TestDefenseRulesOverviewShape' 's#SyncedAt: utcPtr(g.CrowdSecSyncedAt)#SyncedAt: g.CrowdSecSyncedAt#'
run q-dto-node-swap $H/defense_rules.go $H '^TestDefenseRulesOverviewShape' 's#GreyApplied: n.GreyApplied, WouldGrey: n.WouldGrey#GreyApplied: n.WouldGrey, WouldGrey: n.GreyApplied#'
echo "survivors/bad: $survived"
