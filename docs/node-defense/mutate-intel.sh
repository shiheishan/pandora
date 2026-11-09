#!/bin/bash
# IP 情报（ASN 解析 / 守卫 / 分类 / 拉取路径）变异检查：每个变异体必须被测试杀死（出现 FAIL）。
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
run() { # name dir file regex sedexpr
  cd "$PANDORA_REPO/$2" || exit 97
  if [ ! -f "$3" ]; then echo "MISSING  $1 ($3)"; survived=$((survived+1)); return; fi
  cp "$3" /tmp/mut.bak
  sed -i "$5" "$3"
  if cmp -s "$3" /tmp/mut.bak; then echo "$1: NO-CHANGE (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test . -count=1 -run "$4" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mut.bak "$3"
  case "$out" in *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;; *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;; esac
}

P=panel/internal/pkg/ipintel
T='TestLookup|TestParse|TestCheckReplace|TestClassify'
run v4-overlap-check-off $P parse.go "$T" 's/t.v4\[i\].start <= t.v4\[i-1\].end {/t.v4[i].start < t.v4[i-1].start {/'
run v4-overlap-boundary $P parse.go "$T" 's/t.v4\[i\].start <= t.v4\[i-1\].end {/t.v4[i].start < t.v4[i-1].end {/'
run v6-overlap-boundary $P parse.go "$T" 's/c.startLo <= p.endLo)/c.startLo < p.endLo)/'
run v6-overlap-hi-off $P parse.go "$T" 's/c.startHi < p.endHi ||/c.startHi < 0 ||/'
run as0-kept $P parse.go "$T" 's/if asn64 == 0 {/if asn64 == 1<<40 {/'
run bad-ratio-off $P parse.go "$T" 's/float64(bad) > float64(total)\*lim.MaxBadRatio/float64(bad) > float64(total)*2/'
run start-after-end-ok $P parse.go "$T" 's/start.Compare(end) > 0/start.Compare(end) > 1/'
run family-mix-ok $P parse.go "$T" 's/start.Is4() != end.Is4() ||/false ||/'
run row-limit-off $P parse.go "$T" 's/len(t.v4)+len(t.v6) >= lim.MaxRows/len(t.v4)+len(t.v6) >= lim.MaxRows<<20/'
run country-len-off $P parse.go "$T" 's/if len(s) != 2 {/if len(s) != 2 \&\& len(s) != 4 {/'
run unmap-off $P table.go "$T" 's/a = a.Unmap()/_ = a/'
run v4-end-check-off $P table.go "$T" 's/n > t.v4\[i\].end {/n > t.v4[i].end+1<<20 {/'
run v6-end-boundary $P table.go "$T" 's/(hi == r.endHi \&\& lo > r.endLo)/(hi == r.endHi \&\& lo >= r.endLo)/'
run shrink-limit-looser $P guard.go "$T" 's/const MaxShrink = 0.30/const MaxShrink = 0.35/'
run addr-shrink-ignored $P guard.go "$T" 's/ || shrunkU(prev.Addrs4, next.Addrs4)//'
run v6-shrink-ignored $P guard.go "$T" 's/ || shrunk(prev.Rows6, next.Rows6)//'
run floor-asn-ignored $P guard.go "$T" 's/ || next.ASNs < floor.ASNs//'
run classify-found-guard-off $P classify.go "$T" 's/hit != "" \&\& in.Found {\n\t\tev/XX/; 0,/matchVendor(toks, datacenterVendors); hit != "" \&\& in.Found/s//matchVendor(toks, datacenterVendors); hit != ""/'
run vendor-prefix-short $P classify.go "$T" 's/len(v) >= 6 \&\&/len(v) >= 3 \&\&/'
run hk-counts-domestic $P classify.go "$T" 's/ \&\& !hkMoTw(in.GeoCountry)//'
run private-check-off $P classify.go "$T" 's/if in.GeoKind == "loopback" || in.GeoKind == "private" {/if false {/'
run idc-suffix-off $P classify.go "$T" 's/len(t) > 3 \&\& strings.HasSuffix(t, "IDC")/false/'
run carrier-as-datacenter $P classify.go "$T" 's/datacenterWords = \[\]string{"IDC",/datacenterWords = []string{"CHINANET", "IDC",/'

# service：拉取、守卫、回滚、加载
S=panel/internal/module/node/service
R='IPIntel|ClassifySource'
run svc-guard-off $S ip_intel.go "$R" 's/ipintel.CheckReplace(prevStats, st, floor)/ipintel.CheckReplace(prevStats, ipintel.Stats{Rows4: 1 << 30, Rows6: 1 << 30, ASNs: 1 << 30, Addrs4: 1 << 40}, floor)/'
run svc-same-sha-replaced $S ip_intel.go "$R" 's/hasPrev \&\& prev.SHA256 == digest/hasPrev \&\& prev.SHA256 == "x"/'
run svc-no-conditional-header $S ip_lists.go "$R" 's/req.Header.Set("If-None-Match", prev.SourceETag)/_ = prev/'
run svc-304-as-error $S ip_intel.go "$R" 's/if errors.Is(err, errIPIntelNotModified) {/if errors.Is(err, errors.New("x")) {/'
run svc-checksum-off $S ip_intel.go "$R" 's/hex.EncodeToString(sum\[:\]) != m.SHA256/hex.EncodeToString(sum[:]) == "x"/'
run svc-recheck-always $S ip_intel.go "$R" 's/now.Sub(st.checked()) < ipIntelRecheck {/now.Sub(st.checked()) < 0 {/'
run svc-plain-limit-off $S ip_intel.go "$R" 's/if l.n < 0 {/if l.n < -1<<60 {/'
run svc-download-limit-off $S ip_lists.go "$R" 's/int64(len(body)) > maxBytes {/int64(len(body)) > maxBytes<<20 {/'
run svc-stale-inverted $S ip_intel.go "$R" 's/s.now().Sub(\*ref) > ipIntelStaleAfter/s.now().Sub(*ref) < ipIntelStaleAfter/'
run svc-failure-not-recorded $S ip_intel.go "$R" 's/s.repo.RecordIPIntelFailure(context.WithoutCancel(ctx), IPIntelSource, reason, s.now().UTC())/error(nil)/'
run svc-fallback-unflagged $S ip_intel.go "$R" 's/newIPIntelState(m, table, now, i > 0)/newIPIntelState(m, table, now, false)/'
run repo-keeps-three $S ../repo/ip_intel.go "$R" 's/LIMIT 2)/LIMIT 3)/'
run repo-failure-count-flat $S ../repo/ip_intel.go "$R" 's/ip_intel_status.consecutive_failures + 1/1/'
echo "survivors/bad=$survived"
