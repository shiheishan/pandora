#!/bin/bash
# ClientHello 指纹（DEF-601）变异检查：解析与 JA4（internal/tlsfp/ja4.go）、分类（classify.go）、标准库适配（stdlib.go）、
# 节点接线（kernel/defense_fp.go、inbound_tls.go、reality_listener.go、defense_signal.go、reality 的 OnClientHello）、
# 面板侧评分与名称。每个变异体必须被测试杀死。观测函数里的 recover 是兜底、没法注入 panic，不在变异范围内。
# 用法：bash mutate-fp.sh [名字过滤]
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
survived=0
FILTER="${1:-}"
run() { # name file(相对仓库根) pkgdir(相对仓库根) regex sed-expr
  [ -n "$FILTER" ] && [[ "$1" != *$FILTER* ]] && return
  cd "$PANDORA_REPO" || exit 97
  cp "$2" /tmp/mutfp.bak
  sed -i "$5" "$2"
  if cmp -s "$2" /tmp/mutfp.bak; then echo "NO-CHANGE $1 (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(cd "$3" && go test . -count=1 -run "$4" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mutfp.bak "$2"
  case "$out" in
    *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;;
    *"build failed"*) echo "BADBUILD $1 => $out"; survived=$((survived+1)) ;;
    *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;;
  esac
}

FP=pdnd/internal/tlsfp
KR='^(TestScannerFP|TestHelloObserver|TestScenarioNumbers)'
K=pdnd/kernel

# ja4.go：记录与握手解析
J=$FP/ja4.go
run p-record-major $J $FP '^Test' 's#if b\[0\] != 0x16 || b\[1\] != 0x03 {#if b[0] != 0x16 {#'
run p-record-type $J $FP '^Test' 's#if b\[0\] != 0x16 || b\[1\] != 0x03 {#if b[1] != 0x03 {#'
run p-len-zero $J $FP '^Test' 's#if n == 0 || n > maxRecord {#if n > maxRecord {#'
run p-len-max-strict $J $FP '^Test' 's#if n == 0 || n > maxRecord {#if n == 0 || n >= maxRecord {#'
run p-len-max-loose $J $FP '^Test' 's#if n == 0 || n > maxRecord {#if n == 0 || n > maxRecord+1 {#'
run p-short-body $J $FP '^Test' 's#if len(b) < recordHeaderLen+n {#if len(b) < recordHeaderLen+n-1 {#'
run p-hello-type $J $FP '^Test' 's#if b\[0\] != 1 {#if b[0] > 2 {#'
run p-fragment-as-short $J $FP '^Test' 's#return nil, ErrFragmented#return nil, ErrShort#'
run p-sid-31 $J $FP '^Test' 's#len(sid) > 32#len(sid) > 31#'
run p-sid-33 $J $FP '^Test' 's#len(sid) > 32#len(sid) > 33#'
run p-suites-odd $J $FP '^Test' 's#len(suites)%2 != 0 || ##'
run p-suites-empty $J $FP '^Test' 's# || len(suites) == 0##'
run p-comp-empty $J $FP '^Test' 's#!ok || len(comp) == 0#!ok || len(comp) < 0#'
run p-noext-ignored $J $FP '^Test' 's#if r.empty() { // 没有扩展#if false { // 没有扩展#'
run p-ext-trailing $J $FP '^Test' '0,/if !ok || !r.empty() {/{s//if !ok {/}'
run p-sni-flag $J $FP '^Test' 's#h.HasSNI = true#h.HasSNI = false#'
run p-alpn-first $J $FP '^Test' 's#if h.ALPN == nil {#if true {#'
run p-sigalgs-first $J $FP '^Test' 's#if h.SigAlgs == nil {#if true {#'
run p-highest-min $J $FP '^Test' 's#!IsGREASE(v) \&\& v > cur#!IsGREASE(v) \&\& v < cur#'
run p-highest-grease $J $FP '^Test' 's#!IsGREASE(v) \&\& v > cur#v > cur#'
run p-highest-ignored $J $FP '^Test' 's#if highest != 0 {#if false {#'
run g-grease-mask $J $FP '^Test' 's#v\&0x0f0f == 0x0a0a#v\&0x0f0f != 0x0a0a#'
run g-grease-same $J $FP '^Test' 's# \&\& v>>8 == v\&0xff##'

# ja4.go：指纹三段
run v-version-12 $J $FP '^Test' 's#return "12"#return "13"#'
run a-alpn-last $J $FP '^Test' 's#first, last := alpn\[0\], alpn\[len(alpn)-1\]#first, last := alpn[0], alpn[0]#'
run a-alpn-alnum $J $FP '^Test' 's#isAlnum(first) \&\& isAlnum(last)#isAlnum(first) || isAlnum(last)#'
run a-count-cap $J $FP '^Test' 's#if n > 99 {#if n > 100 {#'
run a-sni-d $J $FP '^Test' 's#sni = "d"#sni = "i"#'
run a-version-legacy $J $FP '^Test' 's#versionString(h.Version)#versionString(h.LegacyVersion)#'
run a-ext-count-grease $J $FP '^Test' 's#exts := hexList(h.Extensions, notGREASE)#exts := hexList(h.Extensions, func(uint16) bool { return true })#'
run h-hash-len $J $FP '^Test' 's#\[:12\]#[:11]#'
run h-hex-format $J $FP '^Test' 's#"%04x"#"%x"#'
run b-no-sort $J $FP '^Test' 's#^\t\tsort.Strings(ciphers)$#\t\t_ = ciphers#'
run b-grease-kept $J $FP '^Test' 's#hexList(h.Ciphers, notGREASE)#hexList(h.Ciphers, func(uint16) bool { return true })#'
run c-no-sort $J $FP '^Test' 's#^\t\tsort.Strings(hashed)$#\t\t_ = hashed#'
run c-sni-hashed $J $FP '^Test' 's#v != extServerName \&\& v != extALPN#v != extALPN#'
run c-alpn-hashed $J $FP '^Test' 's#!IsGREASE(v) \&\& v != extServerName \&\& v != extALPN#!IsGREASE(v) \&\& v != extServerName#'
run c-sigalgs-sep $J $FP '^Test' 's#in += "_" + #in += "," + #'
run c-sigalgs-always $J $FP '^Test' 's#if len(h.SigAlgs) > 0 {#if true {#'

# classify.go
C=$FP/classify.go
run k-exact-rule $C $FP '^Test' 's#Rule: RuleExact}#Rule: RuleStructural}#'
run k-nil $C $FP '^Test' 's#if h == nil {#if false {#'
run k-sni-only $C $FP '^Test' 's#if h.HasSNI || len(h.ALPN) > 0 {#if h.HasSNI {#'
run k-alpn-only $C $FP '^Test' 's#if h.HasSNI || len(h.ALPN) > 0 {#if len(h.ALPN) > 0 {#'
run k-enum-min $C $FP '^Test' 's#ciphers >= enumMinCiphers#ciphers > enumMinCiphers#'
run k-enum-exts $C $FP '^Test' 's#exts <= enumMaxExts#exts < enumMaxExts#'
run k-enum-or $C $FP '^Test' 's#ciphers >= enumMinCiphers \&\& exts <= enumMaxExts#ciphers >= enumMinCiphers || exts <= enumMaxExts#'
run k-grease-cipher $C $FP '^Test' '0,/if !IsGREASE(c) {/{s//if !IsGREASE(c) || true {/}'
run k-grease-ext $C $FP '^Test' 's#if !IsGREASE(e) {#if !IsGREASE(e) || true {#'
run k-legacy-max $C $FP '^Test' 's#h.Version <= legacyMaxVersion#h.Version < legacyMaxVersion#'
run k-legacy-zero $C $FP '^Test' 's# \&\& h.Version != 0 {# {#'
run k-table-tool $C $FP '^Test' '0,/ToolNmap,$/{s//ToolLegacy,/}'
run k-table-first $C $FP '^Test' '/t13i130500_f6a34bea2645_193c2c6852e3/d'
run k-table-last $C $FP '^Test' '/t12i040300_058957366436_c54f48fd7c65/d'
run k-table-cert $C $FP '^Test' '/t12i050100_7f27215065b1_e5744cedd59f/d'

# stdlib.go
S=$FP/stdlib.go
run s-nil $S $FP '^Test' 's#if info == nil {#if false {#'
run s-sni $S $FP '^Test' 's#if e == extServerName {#if e == extALPN {#'
run s-alpn-empty $S $FP '^Test' 's# \&\& info.SupportedProtos\[0\] != ""##'
run s-ver-min $S $FP '^Test' 's#!IsGREASE(v) \&\& v > h.Version#!IsGREASE(v) \&\& v < h.Version#'
run s-ver-grease $S $FP '^Test' 's#!IsGREASE(v) \&\& v > h.Version#v > h.Version#'
run s-sigalgs-dropped $S $FP '^Test' 's#h.SigAlgs = append(h.SigAlgs, uint16(s))#_ = s#'

# 节点接线
D=$K/defense_fp.go
run f-gate-tls $D $K "$KR" 's#info.Conn == nil || !fpObserving()#info.Conn == nil#'
run f-gate-reality $D $K "$KR" '0,/if !fpObserving() {/{s//if false {/}'
run f-classify-ignored $D $K "$KR" 's#if !tlsfp.Classify(h).Scanner() {#if false {#'
run f-scenario $D $K "$KR" 's#ScenarioScannerFP, ""#ScenarioTLSGarbage, ""#'
run f-reality-record $D $K "$KR" 's#tlsfp.ParseHandshake(hello)#tlsfp.ParseRecord(hello)#'
run f-chain-dropped $D $K "$KR" 's#return inner(info)#return nil, nil#'
run f-inner-nil $D $K "$KR" 's#if inner == nil {#if true {#'
run f-observe-dropped $D $K "$KR" 's#^\t\tobserveTLSHello(info)$#\t\t_ = info#'
run f-remote-dropped $D $K "$KR" 's#info.Conn.RemoteAddr()#nil#'
run i-explicit-path $K/inbound_tls.go $K "$KR" '0,/return withHelloObserver(out)/{s//return out/}'
run i-default-path $K/inbound_tls.go $K "$KR" 's#^\treturn withHelloObserver(out)$#\treturn out#'
run r-hook-unset $K/reality_listener.go $K "$KR" 's#^\tconfig.OnClientHello = observeRealityHello$#\t_ = observeRealityHello#'
run r-hook-disabled pdnd/internal/reality/handshake_server.go $K "$KR" 's#if c.config.OnClientHello != nil {#if false {#'
run r-clone-dropped pdnd/internal/reality/common.go pdnd/internal/reality '^TestConfigClone' '/^\t\tOnClientHello: *c\.OnClientHello,$/d'
run w-weight-low $K/defense_signal.go $K "$KR" 's#0, 1, 1, 0.5, 0.5, 1, 2, 5, 10, 15, 0, 30, 15,#0, 1, 1, 0.5, 0.5, 1, 2, 5, 10, 15, 0, 30, 14,#'
run w-weight-high $K/defense_signal.go $K "$KR" 's#0, 1, 1, 0.5, 0.5, 1, 2, 5, 10, 15, 0, 30, 15,#0, 1, 1, 0.5, 0.5, 1, 2, 5, 10, 15, 0, 30, 31,#'
run w-name $K/defense_signal.go $K "$KR" 's#^\t"scanner_fp",$#\t"scanner_fx",#'

# 面板：评分、编号、名称
PS=panel/internal/pkg/defprofile
run n-points-low $PS/score.go $PS '^Test' 's#scannerFPPoints   = 25#scannerFPPoints   = 24#'
run n-points-high $PS/score.go $PS '^Test' 's#scannerFPPoints   = 25#scannerFPPoints   = 26#'
run n-evidence-dropped $PS/score.go $PS '^Test' 's#if has(ScenarioScannerFP) {#if false {#'
run n-const-number $PS/profile.go panel/internal/module/node/grpc '^Test' 's#ScenarioScannerFP      = 12#ScenarioScannerFP      = 13#'
run n-overview-name panel/internal/module/node/service/defense_overview.go panel/internal/module/node/grpc '^Test' 's#12: "scanner_fp"#12: "scanner_fx"#'
echo "survivors/bad: $survived"
