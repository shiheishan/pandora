#!/bin/bash
# 内核层桥接（DEF-503）变异检查：节点侧规则合成（kernel/defense_fw.go）、运行循环（kernel/defense_fw_run.go），以及面板侧 syn_scan 的评分与决策入口。
# 每个变异体必须被测试杀死。节点侧的真内核端到端用例需要 root 与 nft，没有 root 会跳过，所以要在 root 下跑。
# 用法：bash mutate-fwbridge.sh [名字过滤]
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
FILTER="${1:-}"
UNIT='^(TestFirewall|TestSynScan|TestScenarioNumbers)'
E2E='^TestKernelFirewallEndToEnd$'
run() { # name dir file regex expr
  [ -n "$FILTER" ] && [[ "$1" != *$FILTER* ]] && return
  cd "$PANDORA_REPO/$2" || exit 97
  if [ ! -f "$3" ]; then echo "MISSING  $1 ($2/$3)"; survived=$((survived+1)); return; fi
  cp "$3" /tmp/mutb.bak
  sed -i "$5" "$3"
  if cmp -s "$3" /tmp/mutb.bak; then echo "NO-CHANGE $1 (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test . -count=1 -run "$4" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mutb.bak "$3"
  case "$out" in
    *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;;
    *"build failed"*) echo "BADBUILD $1 => $out"; survived=$((survived+1)) ;;
    *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;;
  esac
}
K=pdnd/kernel

# defense_fw.go：规则合成
F=defense_fw.go
run a-kernelfw-ignored $K $F "$UNIT" 's/return cfg.KernelFW \&\& (/return true \&\& (/'
run a-l4-or-l5-and $K $F "$UNIT" 's/(cfg.effective(LevelL4) != DefenseOff || cfg.effective(LevelL5) != DefenseOff)/(cfg.effective(LevelL4) != DefenseOff \&\& cfg.effective(LevelL5) != DefenseOff)/'
run a-l5-ignored $K $F "$UNIT" 's/ || cfg.effective(LevelL5) != DefenseOff)/)/'
run a-l4-ignored $K $F "$UNIT" 's/(cfg.effective(LevelL4) != DefenseOff || /(/'
run b-scan-no-served-check $K $F "$UNIT" 's/r.Scan.Enabled = l4 != DefenseOff \&\& len(r.ServedPorts) > 0/r.Scan.Enabled = l4 != DefenseOff/'
run b-scan-ignores-l4-off $K $F "$UNIT" 's/r.Scan.Enabled = l4 != DefenseOff \&\& len(r.ServedPorts) > 0/r.Scan.Enabled = len(r.ServedPorts) > 0/'
run b-drop-in-monitor $K $F "$UNIT" 's/r.Scan.Drop = l4 == DefenseEnforce/r.Scan.Drop = l4 != DefenseOff/'
run b-served-cap-off-by-one $K $F "$UNIT" 's/out = out\[:n\]/out = out[:n-1]/'
run b-served-not-sorted $K $F "$UNIT" '0,/^\tsort.Ints(out)$/{/^\tsort.Ints(out)$/d}'
run c-never-cap-boundary $K $F "$UNIT" 's/len(out) >= fwhelper.MaxNeverBlock/len(out) > fwhelper.MaxNeverBlock/'
run c-never-fixed-dropped $K $F "$UNIT" 's/for _, p := range fwAlwaysNever {/for _, p := range []netip.Prefix{} {/'
run c-never-config-dropped $K $F "$UNIT" 's/for _, p := range cfg.NeverBlock {/for _, p := range []netip.Prefix{} {/'
run c-never-good-unsorted $K $F "$UNIT" 's/return srcs\[i\].Less(srcs\[j\])/return false/'
run c-never-v6-width $K $F "$UNIT" 's/p = netip.PrefixFrom(a, 64)/p = netip.PrefixFrom(a, 128)/'
run c-never-v4-width $K $F "$UNIT" 's/p = netip.PrefixFrom(a, 32)/p = netip.PrefixFrom(a, 24)/'
run c-never-no-dedup $K $F "$UNIT" 's/!p.IsValid() || seen\[p\] {/!p.IsValid() {/'
# 放行名单溢出时必须整层退化成只标记不丢（I1）：这两条变异体让 fail-safe 失效。
run c-never-truncation-not-reported $K $F "$UNIT" 's/\t\ttruncated = true/\t\ttruncated = false/'
run c-never-overflow-still-drops $K $F "$UNIT" 's/\t\tr.Scan.Drop = false/\t\tr.Scan.Drop = true/'
run d-deny-level-filter $K $F "$UNIT" 's/e.Level != defrules.LevelTemp \&\& e.Level != defrules.LevelLong/e.Level != defrules.LevelTemp \&\& false/'
run d-deny-mode-monitor $K $F "$UNIT" 's/in.Cfg.effective(int(e.Level)) != DefenseEnforce ||/in.Cfg.effective(int(e.Level)) == DefenseOff ||/'
run d-deny-observe-included $K $F "$UNIT" 's/e.Reason\&defrules.ReasonObserve != 0 {/e.Reason\&defrules.ReasonObserve == 100 {/'
run d-deny-expired-boundary $K $F "$UNIT" 's/!in.Now.Before(e.Deadline) ||/in.Now.After(e.Deadline) ||/'
run d-deny-keeps-earliest $K $F "$UNIT" 's/return picked\[i\].Deadline.After(picked\[j\].Deadline)/return picked[i].Deadline.Before(picked[j].Deadline)/'
run d-deny-cap-off-by-one $K $F "$UNIT" 's/picked = picked\[:fwhelper.MaxDeny\]/picked = picked[:fwhelper.MaxDeny-1]/'
run d-deny-expiry-jitter $K $F "$UNIT" 's/ExpiresUnix: e.Deadline.Unix()}/ExpiresUnix: e.Deadline.Unix() + int64(in.Now.Nanosecond()\/500000000)}/'
run d-deny-unsorted $K $F "$UNIT" 's/return out\[i\].ExpiresUnix < out\[j\].ExpiresUnix/return false/; s/if out\[i\].Prefix != out\[j\].Prefix {/if false {/'

# defense_fw_run.go：运行循环
R=defense_fw_run.go
run e-always-write $K $R "$UNIT" 's/if bytes.Equal(canon, b.last) {/if bytes.Equal(canon, nil) {/'
run e-disabled-creates-file $K $R "$UNIT" 's/if !rules.Enabled \&\& b.last == nil {/if false {/'
run e-old-disabled-rewritten $K $R "$UNIT" 's/perr == nil \&\& !old.Enabled/perr == nil \&\& old.Enabled/'
run e-min-write-boundary $K $R "$UNIT" 's/now.Sub(b.lastWrite) < fwMinWrite/now.Sub(b.lastWrite) <= fwMinWrite/'
run e-min-write-removed $K $R "$UNIT" 's/if b.last != nil \&\& !b.lastWrite.IsZero() \&\& now.Sub(b.lastWrite) < fwMinWrite {/if false {/'
run e-seq-not-bumped $K $R "$UNIT" 's/^\tb.seq++$/\t_ = b.seq/'
run e-write-warn-not-reset $K $R "$UNIT" 's/^\tb.warnOnce("write", "")$/\t_ = b/'
run e-perm-wide $K $R "$UNIT" 's/f.Chmod(0o600)/f.Chmod(0o644)/'
run e-tmp-left-behind $K $R "$UNIT" 's/^\t\t\t_ = os.Remove(tmp)$/\t\t\t_ = tmp/'
run e-limit-off $K $R "$UNIT" 's/io.LimitReader(f, limit+1)/io.LimitReader(f, limit)/'
run e-helper-status-ignored $K $R "$UNIT" 's/if st.OK {/if true {/'
run e-snapshot-stale-boundary $K $R "$UNIT" 's/age > fwSnapshotStale/age >= fwSnapshotStale/'
run e-snapshot-future-boundary $K $R "$UNIT" 's/age < -time.Minute/age <= -time.Minute/'
run e-snapshot-future-accepted $K $R "$UNIT" 's/ || age < -time.Minute//'
run e-snapshot-same-reemit $K $R "$UNIT" 's/known \&\& f.ExpiresSec <= prev/known \&\& f.ExpiresSec < prev/'
run e-snapshot-regrow-ignored $K $R "$UNIT" 's/known \&\& f.ExpiresSec <= prev/known \&\& f.ExpiresSec <= prev+1000/'
run e-seen-not-updated $K $R "$UNIT" 's/^\tb.seen = next$/\t_ = next/'
run e-zone-accepted $K $R "$UNIT" 's/a.Zone() != ""/false/'
run e-multicast-accepted $K $R "$UNIT" 's/a.IsUnspecified() || a.IsMulticast()/a.IsUnspecified()/'
run e-slash64-not-trimmed $K $R "$UNIT" 's/strings.TrimSuffix(strings.TrimSpace(s), "\/64")/strings.TrimSpace(s)/'
run e-reads-when-inactive $K $R "$UNIT" 's/^\tif fwActive(cfg) {$/\tif true {/'
run e-bridge-panics-escape $K $R "$UNIT" 's/b.warnOnce("panic", "内核层桥接 panic，已跳过这一轮", "panic", r)/panic(r)/'

# 真内核端到端：never-block 与 deny 的关键逻辑在真 nft 里也要被测试抓到
run k-never-fixed-dropped-e2e $K $F "$E2E" 's/for _, p := range fwAlwaysNever {/for _, p := range []netip.Prefix{} {/'
run k-good-never-dropped-e2e $K $F "$E2E" 's/p = netip.PrefixFrom(a, 32)/p = netip.PrefixFrom(a, 24)/'
run k-drop-flag-e2e $K $F "$E2E" 's/r.Scan.Drop = l4 == DefenseEnforce/r.Scan.Drop = false/'
run k-deny-mode-e2e $K $F "$E2E" 's/in.Cfg.effective(int(e.Level)) != DefenseEnforce ||/false ||/'

# 面板侧：syn_scan 的评分与决策入口
run p-syn-points-79 panel/internal/pkg/defprofile score.go '^(TestSynScan)' 's/synScanPoints = 80/synScanPoints = 79/'
run p-syn-ignored panel/internal/pkg/defprofile score.go '^(TestSynScan)' 's/if has(ScenarioSynScan) {/if false {/'
run p-decide-threshold panel/internal/module/node/service defense_decide.go '^(TestSynScanTriggersL4WithoutEventThresholdPG)$' 's/ || hasScenario(r.Scenarios, defprofile.ScenarioSynScan)//'
run p-hasscenario-negated panel/internal/module/node/service defense_decide.go '^(TestHasScenario)$' 's/err == nil \&\& v == n/err == nil \&\& v != n/'
run p-hasscenario-trim panel/internal/module/node/service defense_decide.go '^(TestHasScenario)$' 's/strconv.Atoi(strings.TrimSpace(f))/strconv.Atoi(f)/'
run p-name-missing panel/internal/module/node/wire ../service/defense_overview.go '^TestDefenseScenarioNamesMatchWire$' 's/11: "syn_scan", //'
run p-name-wrong panel/internal/module/node/wire ../service/defense_overview.go '^TestDefenseScenarioNamesMatchWire$' 's/11: "syn_scan"/11: "syn_scanner"/'
run p-const-wrong panel/internal/module/node/wire ../../../pkg/defprofile/profile.go '^TestProfileScenarioConstantsMatchWire$' 's/ScenarioSynScan        = 11/ScenarioSynScan        = 13/'
echo "survivors/bad: $survived"
