#!/bin/bash
# 内核层助手（DEF-502，pdnd/fwhelper）变异检查：规则校验、前缀规整、nft 脚本渲染、应用与回退、检测快照、nft 调用。每个变异体必须被测试杀死。
# 真 nft 的用例需要 root 与 nft（在新网络命名空间里跑，不碰宿主防火墙）；没有的话这些用例会跳过，变异就会存活，所以要在 root 下跑。
# 用法：bash mutate-fwhelper.sh [名字过滤]
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
FILTER="${1:-}"
D=pdnd/fwhelper
run() { # name file regex expr [dir]
  [ -n "$FILTER" ] && [[ "$1" != *$FILTER* ]] && return
  local dir="${5:-$D}"
  cd "$PANDORA_REPO/$dir" || exit 97
  if [ ! -f "$2" ]; then echo "MISSING  $1 ($2)"; survived=$((survived+1)); return; fi
  cp "$2" /tmp/mutf.bak
  if [[ "$4" == perl:* ]]; then perl -0pi -e "${4#perl:}" "$2"; else sed -i "$4" "$2"; fi
  if cmp -s "$2" /tmp/mutf.bak; then echo "NO-CHANGE $1 (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test . -count=1 -run "$3" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mutf.bak "$2"
  case "$out" in
    *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;;
    *"build failed"*) echo "BADBUILD $1 => $out"; survived=$((survived+1)) ;;
    *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;;
  esac
}
ALL='.'

# rules.go：解析与校验
run r-version-unchecked rules.go "$ALL" 's/if r.Version != Version {/if false {/'
run r-disabled-still-validated rules.go "$ALL" 's/if !r.Enabled {/if false {/'
run r-served-limit-boundary rules.go "$ALL" 's/len(r.ServedPorts) > MaxServedPorts/len(r.ServedPorts) >= MaxServedPorts/'
run r-never-limit-boundary rules.go "$ALL" 's/len(r.NeverBlock) > MaxNeverBlock/len(r.NeverBlock) >= MaxNeverBlock/'
run r-deny-limit-boundary rules.go "$ALL" 's/len(r.Deny) > MaxDeny/len(r.Deny) >= MaxDeny/'
run r-port-low-boundary rules.go "$ALL" 's/if p < 1 || p > 65535 {/if p < 0 || p > 65535 {/'
run r-port-high-boundary rules.go "$ALL" 's/if p < 1 || p > 65535 {/if p < 1 || p > 65536 {/'
run r-scan-without-ports-allowed rules.go "$ALL" 's/if r.Scan.Enabled \&\& len(c.Served) == 0 {/if false {/'
run r-scan-params-unchecked rules.go "$ALL" 's/if err := r.Scan.check(); err != nil {/if err := r.Scan.check(); false \&\& err != nil {/'
run r-scan-disabled-still-checked rules.go "$ALL" 's/^\tif !s.Enabled {$/\tif false {/'
run r-fastrate-low rules.go "$ALL" 's/s.FastRate < 1 /s.FastRate < 2 /'
run r-fastrate-high rules.go "$ALL" 's/s.FastRate > 10000/s.FastRate >= 10000/'
run r-fastburst-low rules.go "$ALL" 's/s.FastBurst < 1 /s.FastBurst < 2 /'
run r-fastburst-high rules.go "$ALL" 's/s.FastBurst > 10000/s.FastBurst >= 10000/'
run r-slowrate-low rules.go "$ALL" 's/s.SlowPerMin < 1 /s.SlowPerMin < 2 /'
run r-slowrate-high rules.go "$ALL" 's/s.SlowPerMin > 100000/s.SlowPerMin >= 100000/'
run r-slowburst-low rules.go "$ALL" 's/s.SlowBurst < 1 /s.SlowBurst < 2 /'
run r-slowburst-high rules.go "$ALL" 's/s.SlowBurst > 10000/s.SlowBurst >= 10000/'
run r-ttl-low rules.go "$ALL" 's/s.TTLSec < 60 /s.TTLSec < 61 /'
run r-ttl-high rules.go "$ALL" 's/s.TTLSec > 86400/s.TTLSec >= 86400/'
run r-deny-expiry-unchecked rules.go "$ALL" 's/if d.ExpiresUnix < 1 {/if false {/'
run r-deny-expired-kept rules.go "$ALL" 's/if ttl < time.Second {/if false {/'
run r-deny-expired-boundary rules.go "$ALL" 's/if ttl < time.Second {/if ttl <= time.Second {/'
run r-deny-ttl-not-clamped rules.go "$ALL" 's/TTL: min(ttl, maxDenyTTL)/TTL: ttl/'
run r-prefix-unmasked-allowed rules.go "$ALL" 's/case p != p.Masked():/case false:/'
run r-prefix-4in6-allowed rules.go "$ALL" 's/case a.Is4In6():/case false:/'
run r-min4-boundary rules.go "$ALL" 's/a.Is4() \&\& p.Bits() < minBits4/a.Is4() \&\& p.Bits() <= minBits4/'
run r-min6-boundary rules.go "$ALL" 's/a.Is6() \&\& p.Bits() < minBits6/a.Is6() \&\& p.Bits() <= minBits6/'
run r-min4-removed rules.go "$ALL" 's/a.Is4() \&\& p.Bits() < minBits4/false/'
run r-unknown-fields-allowed rules.go "$ALL" 's/^\tdec.DisallowUnknownFields()$/\t_ = dec/'
run r-trailing-data-allowed rules.go "$ALL" 's/!errors.Is(err, io.EOF) {/errors.Is(err, io.EOF) \&\& false {/'
run r-size-boundary rules.go "$ALL" 's/if len(data) > MaxFileBytes {/if len(data) >= MaxFileBytes {/'
run r-families-swapped rules.go "$ALL" 's/^\t\tif p.Addr().Is4() {$/\t\tif p.Addr().Is6() {/'
run r-ports-not-sorted rules.go "$ALL" 's/return c.Served\[i\] < c.Served\[j\]/return false/'

# prefix.go：嵌套前缀规整
run p-ancestor-skips-equal prefix.go "$ALL" 's/for b := p.Bits(); b >= 0; b-- {/for b := p.Bits() - 1; b >= 0; b-- {/'
run p-merge-order-reversed prefix.go "$ALL" 's/return a.Bits() < b.Bits()$/return a.Bits() > b.Bits()/'
run p-disjoint-equal-ttl-splits prefix.go "$ALL" 's/case kept\[q\] >= e.TTL:/case kept[q] > e.TTL:/'
run p-disjoint-longer-ttl-ignored prefix.go "$ALL" 's/case kept\[q\] >= e.TTL:/case true:/'
run p-subtract-starts-too-early prefix.go "$ALL" 's/for b := outer.Bits() + 1; b <= inner.Bits(); b++ {/for b := outer.Bits(); b <= inner.Bits(); b++ {/'
run p-subtract-stops-early prefix.go "$ALL" 's/for b := outer.Bits() + 1; b <= inner.Bits(); b++ {/for b := outer.Bits() + 1; b < inner.Bits(); b++ {/'
run p-subtract-no-flip prefix.go "$ALL" 's/netip.PrefixFrom(flipBit(on.Addr(), b-1), b)/netip.PrefixFrom(on.Addr(), b)/'
run p-flip-wrong-mask prefix.go "$ALL" 's/0x80 >> (bit % 8)/0x80 >> (bit % 7)/'
run p-cap-removed prefix.go "$ALL" 's/if len(kept) > maxDenyElements {/if false {/'
run p-old-ttl-lost prefix.go "$ALL" 's/kept\[piece\] = old/kept[piece] = e.TTL; _ = old/'

# render.go：nft 脚本
R=render.go
run n-syn-match-weakened $R "$ALL" 's/synOnly = "tcp flags \& (syn|ack) == syn"/synOnly = "tcp flags syn"/'
run n-chunk-boundary $R "$ALL" 's/elemsPerLine = 500/elemsPerLine = 501/'
run n-chain-priority $R "$ALL" 's/priority -300; policy accept;/priority -299; policy accept;/'
run n-chain-policy-drop $R "$ALL" 's/policy accept;/policy drop;/'
run n-disabled-keeps-table $R "$ALL" '/^\t\tfmt.Fprintf(&b, "delete table %s\\n", t)$/d'
run n-chain-not-flushed $R "$ALL" '/fmt.Fprintf(b, "flush chain %s in\\n", t)/d'
run n-deny-not-flushed $R "$ALL" '/fmt.Fprintf(b, "flush set %s deny%s\\n", t, f.suffix)/d'
run n-never-not-flushed $R "$ALL" '/fmt.Fprintf(b, "flush set %s never%s\\n", t, f.suffix)/d'
run n-served-not-flushed $R "$ALL" '/fmt.Fprintf(b, "flush set %s served\\n", t)/d'
run n-never-after-deny $R "$ALL" 'perl:s/(\tfor _, f := range families \{\n\t\tfmt.Fprintf\(b, "add rule %s in %s saddr \@never%s accept\\n", t, f.ip, f.suffix\)\n\t\}\n)(\tfor _, f := range families \{\n\t\tfmt.Fprintf\(b, "add rule %s in %s %s saddr \@deny%s counter name deny_dropped drop\\n", t, synOnly, f.ip, f.suffix\)\n\t\}\n)/$2$1/'
run n-monitor-drops $R "$ALL" 's/^\tdrop := ""$/\tdrop := " drop"/'
run n-enforce-without-scan-drop $R "$ALL" 's/^\tif c.Scan.Drop {$/\tif false {/'
run n-monitor-has-scan-drop $R "$ALL" 's/^\tif c.Scan.Drop {$/\tif true {/'
run n-fast-rate-swapped $R "$ALL" 's/f.scanKey, c.Scan.FastRate, c.Scan.FastBurst, flag/f.scanKey, c.Scan.FastBurst, c.Scan.FastRate, flag/'
run n-slow-rate-swapped $R "$ALL" 's/f.scanKey, c.Scan.SlowPerMin, c.Scan.SlowBurst, flag/f.scanKey, c.Scan.SlowBurst, c.Scan.SlowPerMin, flag/'
run n-flag-ttl-wrong $R "$ALL" 's/f.suffix, f.scanKey, c.Scan.TTLSec, drop)/f.suffix, f.scanKey, c.Scan.FastRate, drop)/'
run n-v6-key-unmasked $R "$ALL" 's/scanKey: "ip6 saddr \& ffff:ffff:ffff:ffff::"/scanKey: "ip6 saddr"/'
run n-v6-mask-wrong $R "$ALL" 's/ffff:ffff:ffff:ffff::"}/ffff:ffff:ffff::"}/'
run n-scan-drop-lookup-unmasked $R "$ALL" 's/synOnly, f.scanKey, f.suffix)/synOnly, f.ip+" saddr", f.suffix)/'
run n-served-negated $R "$ALL" 's/tcp dport != @served"/tcp dport == @served"/'
run n-scan-disabled-still-detects $R "$ALL" 's/^\tif !c.Scan.Enabled {$/\tif false {/'
run n-deny-ttl-units $R "$ALL" 's/int(e.TTL.Seconds())/int(e.TTL.Minutes())/'
run n-reset-keeps-table $R "$ALL" 's/return fmt.Sprintf("add table %s\\ndelete table %s\\n", t, t) + Render(c)/_ = t; return Render(c)/'

# apply.go：应用与回退
A=apply.go
run a-skip-ignores-inputs $A "$ALL" 's/if prev.Inputs == st.Inputs \&\& exists == c.Enabled {/if exists == c.Enabled {/'
run a-skip-ignores-table $A "$ALL" 's/if prev.Inputs == st.Inputs \&\& exists == c.Enabled {/if prev.Inputs == st.Inputs \&\& (exists || !exists) {/'
run a-inputs-ignore-ports $A "$ALL" 's/^\tfmt.Fprintf(sum, "\\n%v", c.Served)$/\t_ = sum/'
run a-inputs-ignore-file $A "$ALL" 's/^\tsum.Write(data)$/\t_ = data/'
run a-check-skipped $A "$ALL" 's/if err := h.Runner.Check(ctx, script); err != nil {/if false {/'
run a-reset-unchecked $A "$ALL" 's/if err2 := h.Runner.Check(ctx, reset); err2 != nil {/if false {/'
run a-last-good-not-saved $A "$ALL" 's/^\tif source == "rules" {$/\tif false {/'
run a-fallback-with-table $A "$ALL" 's/err == nil \&\& !exists {$/err == nil \&\& (exists || !exists) {/'
run a-fallback-never $A "$ALL" 's/if exists, err := h.Runner.TableExists(ctx); err == nil \&\& !exists {$/if false {/'
run a-silent-exit-with-table $A "$ALL" 's/err == nil \&\& !exists {$/err == nil \&\& exists {/'
run a-silent-exit-ignores-last-good $A "$ALL" 's/errors.Is(err, os.ErrNotExist) {$/err == nil {/'
run a-status-mode $A "$ALL" 's/append(data, .\\n.), 0o644)/append(data, 0x0a), 0o600)/'
run a-last-good-mode $A "$ALL" 's/data, 0o600); err != nil {/data, 0o644); err != nil {/'
run a-listening-not-merged $A "$ALL" 's/c.Served = unionPorts(c.Served, ports)/_ = ports/'
run a-listening-error-ignored $A "$ALL" 's/if ports, err = h.Listening(); err != nil {/if ports, err = h.Listening(); false \&\& err != nil {/'
run a-read-limit-boundary $A "$ALL" 's/len(data) > MaxFileBytes {/len(data) >= MaxFileBytes {/'
run a-failure-loses-description $A "$ALL" 's/^\t\tst = prev$/\t\tst = Status{}/'
run a-error-not-recorded $A "$ALL" 's/st.At, st.OK, st.Applied, st.Reset, st.Error = now, false, false, false, applyErr.Error()/st.At, st.OK, st.Applied, st.Reset = now, false, false, false/'
run a-union-keeps-zero $A "$ALL" 's/if p != 0 \&\& !seen\[p\] {/if !seen[p] {/'
run a-union-dups $A "$ALL" 's/if p != 0 \&\& !seen\[p\] {/if p != 0 {/'
run a-snapshot-not-exported $A "$ALL" 's/^\th.exportSnapshot(ctx, now)$/\t_ = now/'
run a-compile-without-now $A "$ALL" 's/rules.Compile(now)/rules.Compile(time.Time{})/'

# snapshot.go：检测快照
S=snapshot.go
run s-table-gone-keeps-file $S "$ALL" 's/^\tif !exists {$/\tif !exists \&\& false {/'
run s-nil-flagged-written-as-null $S "$ALL" 's/^\tif snap.Flagged == nil {$/\tif false {/'
run s-at-not-set $S "$ALL" 's/^\tsnap.At = now$/\t_ = now/'
run s-mode $S "$ALL" 's/append(data, .\\n.), 0o644)/append(data, 0x0a), 0o600)/'
run s-elem-timeout-ignored $S "$ALL" 's/^\t\t\t\ttimeout = \*obj.Elem.Timeout$/\t\t\t\t_ = obj/'
run s-elem-expires-ignored $S "$ALL" 's/^\t\t\t\texpires = \*obj.Elem.Expires$/\t\t\t\t_ = obj/'
run s-string-elem-dropped $S "$ALL" 's/if err := json.Unmarshal(raw, \&addr); err == nil {/if err := json.Unmarshal(raw, \&addr); false \&\& err == nil {/'
run s-addr-not-normalized $S "$ALL" 's/^\t\tout\[i\].Addr = a.String()$/\t\t_ = a/'
run s-cap-removed $S "$ALL" 's/^\tif len(out) > maxFlagged {$/\tif false {/'
run s-deny-counter-lost $S "$ALL" 's/denyDropped = item.Counter.Packets/scanFlagged = item.Counter.Packets/'
run s-scan-counter-lost $S "$ALL" 's/scanFlagged = item.Counter.Packets$/denyDropped = item.Counter.Packets/'

# nft.go：真 nft 调用与监听端口
N=nft.go
run x-check-really-applies $N "$ALL" 's/r.run(ctx, script, "-c", "-f", "-")/r.run(ctx, script, "-f", "-")/'
run x-missing-table-is-error $N "$ALL" 's/strings.Contains(text, "No such file or directory")/strings.Contains(text, "No such file or directory") \&\& false/'
run x-listen-state $N "$ALL" 's/fields\[3\] != "0A"/fields[3] == "0A"/'
run x-tcp-missing-ignored $N "$ALL" 's/if i == 1 \&\& errors.Is(err, os.ErrNotExist) {/if (i == 1 || i == 0) \&\& errors.Is(err, os.ErrNotExist) {/'
run x-snapshot-skips-v6 $N "$ALL" 's/\[\]string{"scanners4", "scanners6"}/[]string{"scanners4"}/'
run x-snapshot-counters-ignored $N "$ALL" 's/snap.DenyDropped, snap.ScanFlagged, snap.ScanDropped, err = ParseSnapshotCounters(out)/_, _, _, err = ParseSnapshotCounters(out)/'

# 子命令
run c-root-not-required defense_apply_cmd.go 'TestDefenseApplyRefusesArgsAndNonRoot' 's/if geteuid() != 0 {/if false {/' pdnd
run c-args-accepted defense_apply_cmd.go 'TestDefenseApplyRefusesArgsAndNonRoot' 's/if len(args) != 0 {/if false {/' pdnd

echo "survivors/bad: $survived"
