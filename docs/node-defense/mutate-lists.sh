#!/bin/bash
# 前缀名单（DEF-307）变异检查：解析与集合（ipintel/lists.go）、分类接入（classify.go）、拉取与加载（service/ip_lists.go）。每个变异体必须被测试杀死。
# 用法：bash mutate-lists.sh [名字过滤]
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
FILTER="${1:-}"
run() { # name dir file regex expr
  [ -n "$FILTER" ] && [[ "$1" != *$FILTER* ]] && return
  cd "$PANDORA_REPO/$2" || exit 97
  if [ ! -f "$3" ]; then echo "MISSING  $1 ($3)"; survived=$((survived+1)); return; fi
  cp "$3" /tmp/mutl.bak
  if [[ "$5" == perl:* ]]; then perl -0pi -e "${5#perl:}" "$3"; else sed -i "$5" "$3"; fi
  if cmp -s "$3" /tmp/mutl.bak; then echo "NO-CHANGE $1 (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test . -count=1 -run "$4" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mutl.bak "$3"
  case "$out" in
    *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;;
    *"build failed"*) echo "BADBUILD $1 => $out"; survived=$((survived+1)) ;;
    *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;;
  esac
}

I=panel/internal/pkg/ipintel
L=lists.go
IR='TestParsePrefix|TestParseCloud|TestPrefixSet|TestCheckListReplace|TestClassifyListHits'
run l-min4-looser $I $L "$IR" 's/listMinBits4 = 8/listMinBits4 = 7/'
run l-min4-stricter $I $L "$IR" 's/listMinBits4 = 8/listMinBits4 = 9/'
run l-min6-looser $I $L "$IR" 's/listMinBits6 = 16/listMinBits6 = 15/'
run l-min6-stricter $I $L "$IR" 's/listMinBits6 = 16/listMinBits6 = 17/'
run l-wide-boundary $I $L "$IR" 's/a.Is4() \&\& bits < listMinBits4/a.Is4() \&\& bits <= listMinBits4/'
run l-wide-v6-boundary $I $L "$IR" 's/a.Is6() \&\& bits < listMinBits6/a.Is6() \&\& bits <= listMinBits6/'
run l-4in6-not-shifted $I $L "$IR" 's/\t\tbits -= 96/\t\tbits -= 0/'
run l-trailing-comment-kept $I $L "$IR" 's/strings.IndexAny(line, " \\t#")/strings.IndexAny(line, " \\t")/'
run l-comment-lines-parsed $I $L "$IR" "s/if line == \"\" || line\[0\] == '#' {/if line == \"\" {/"
run l-blank-lines-parsed $I $L "$IR" "s/if line == \"\" || line\[0\] == '#' {/if line[0] == '#' {/"
run l-empty-list-accepted $I $L "$IR" 's/if len(out) == 0 {/if false {/'
run l-entry-limit-off-by-one $I $L "$IR" 's/len(out) > lim.MaxEntries/len(out) >= lim.MaxEntries/'
run l-cidr-entry-limit-off-by-one $I $L "$IR" 's/len(raw) > lim.MaxEntries/len(raw) >= lim.MaxEntries/'
run l-cidr-empty-accepted $I $L "$IR" 's/if len(raw) == 0 {/if false {/'
run l-aws-v6-dropped $I $L "$IR" 's/for _, p := range doc.V6 {/for _, p := range doc.V6[:0] {/'
run l-gcp-v6-dropped $I $L "$IR" 's/case p.V6 != "":/case false:/'
run l-gcp-missing-field-accepted $I $L "$IR" 'perl:s/\t\tdefault:\n\t\t\treturn nil, fmt.Errorf\("%w: 有一条既没有 ipv4Prefix 也没有 ipv6Prefix", ErrBadData\)/\t\tdefault:\n\t\t\tcontinue/'
run l-bad-line-skipped $I $L "$IR" 'perl:s/return nil, fmt.Errorf\("%w: 不是合法的地址 %q", ErrBadData, line\)/continue/'
run l-contains-wrong-side $I $L "$IR" 's/return i > 0 \&\& !runs\[i-1\].e.less(key)/return i > 0 \&\& runs[i-1].e.less(key)/'
run l-contains-search-inverted $I $L "$IR" 's/return key.less(runs\[i\].s)/return !key.less(runs[i].s)/'
run l-contains-end-exclusive $I $L "$IR" 's/!runs\[i-1\].e.less(key)/key.less(runs[i-1].e)/'
run l-contains-v4-shift $I $L "$IR" 's/uint64(b\[0\])<<24/uint64(b[0])<<23/'
run l-stats-addrs-off-by-one $I $L "$IR" 's/r.e.lo - r.s.lo + 1/r.e.lo - r.s.lo/'
run l-encode-v4-end $I $L "$IR" 's/cidrs4(r.s.lo, r.e.lo, emit)/cidrs4(r.s.lo, r.e.lo-1, emit)/'
run l-replace-floor-boundary $I $L "$IR" 's/if rows < minRows {/if rows <= minRows {/'
run l-replace-no-prev-check $I $L "$IR" 's/if was > 0 \&\& float64(rows)/if false \&\& float64(rows)/'
run l-replace-shrink-boundary $I $L "$IR" 's/float64(rows) < float64(was)\*(1-maxShrink)/float64(rows) <= float64(was)*(1-maxShrink)/'
run l-replace-shrink-sign $I $L "$IR" 's/float64(was)\*(1-maxShrink)/float64(was)*(1+maxShrink)/'
run l-replace-v6-ignored $I $L "$IR" 's/rows := next.Rows4 + next.Rows6/rows := next.Rows4/'

run k-tor-ignored $I classify.go "$IR" 's/if in.Tor {/if false {/'
run k-tor-medium $I classify.go "$IR" 's/set(c, KindTor, ConfHigh, "list:tor_exit")/set(c, KindTor, ConfMedium, "list:tor_exit")/'
run k-tor-before-scanner $I classify.go "$IR" 'perl:s/(\tif hit := matchVendor\(toks, scannerVendors\); hit != "" \&\& in.Found \{\n\t\treturn set\(c, KindScanner, ConfHigh, "asn_name:"\+hit\)\n\t\}\n)(\tif in.Tor \{\n\t\treturn set\(c, KindTor, ConfHigh, "list:tor_exit"\)\n\t\}\n)/$2$1/'
run k-cloud-ignored $I classify.go "$IR" 's/if in.CloudList != "" {/if false {/'
run k-cloud-high $I classify.go "$IR" 's/set(c, KindDatacenter, ConfMedium, "list:"+in.CloudList)/set(c, KindDatacenter, ConfHigh, "list:"+in.CloudList)/'
run k-cloud-evidence $I classify.go "$IR" 's/"list:"+in.CloudList/"geo:"+in.CloudList/'
run k-cloud-before-vendor $I classify.go "$IR" 'perl:s/(\tif in.CloudList != "" \{.*?\n\t\}\n)//s; s/(\tif hit := matchVendor\(toks, datacenterVendors\))/\tif in.CloudList != "" {\n\t\treturn set(c, KindDatacenter, ConfMedium, "list:"+in.CloudList)\n\t}\n$1/'

S=panel/internal/module/node/service
SR='IPList|TestFetchConditional|TestRefreshIPLists|TestDefaultIPListSources'
P=ip_lists.go
run s-tor-shrink $S $P "$SR" 's/MinRows: 300, MaxShrink: 0.6/MinRows: 300, MaxShrink: 0.3/'
run s-tor-floor $S $P "$SR" 's/MinRows: 300, MaxShrink: 0.6/MinRows: 30, MaxShrink: 0.6/'
run s-aws-floor $S $P "$SR" 's/MinRows: 1000,/MinRows: 100,/'
run s-gcp-floor $S $P "$SR" 's/MinRows: 60,/MinRows: 6,/'
run s-aws-not-cloud $S $P "$SR" 's/ipintel.ParseAWSRanges, MinRows: 1000, MaxShrink: ipintel.MaxShrink, Cloud: true/ipintel.ParseAWSRanges, MinRows: 1000, MaxShrink: ipintel.MaxShrink/'
run s-no-sha-dedupe $S $P "$SR" 's/if hasPrev \&\& prev.SHA256 == digest {/if false {/'
run s-304-is-error $S $P "$SR" 's/if errors.Is(err, errIPIntelNotModified) {/if false {/'
run s-guard-ignores-prev $S $P "$SR" 's/CheckListReplace(prevStats, st, src.MinRows, src.MaxShrink)/CheckListReplace(ipintel.Stats{Rows4: 0 * prevStats.Rows4}, st, src.MinRows, src.MaxShrink)/'
run s-guard-ignores-floor $S $P "$SR" 's/CheckListReplace(prevStats, st, src.MinRows, src.MaxShrink)/CheckListReplace(prevStats, st, 0, src.MaxShrink)/'
run s-prev-v6-ignored $S $P "$SR" 's/prevStats = ipintel.Stats{Rows4: prev.Rows4, Rows6: prev.Rows6}/prevStats = ipintel.Stats{Rows4: prev.Rows4}/'
run s-failure-not-recorded $S $P "$SR" 's/s.repo.RecordIPIntelFailure(context.WithoutCancel(ctx), src.Name, reason, s.now().UTC())/error(nil)/'
run s-error-not-joined $S $P "$SR" 's/return changed, errors.Join(errs...)/return changed, nil/'
run s-recheck-forever $S $P "$SR" 's/if st := s.lists.state\[src.Name\]; st != nil \&\& now.Sub(st.checked) < ipIntelRecheck {/if st := s.lists.state[src.Name]; st != nil {/'
run s-fellback-not-flagged $S $P "$SR" 's/checked: now, fellBack: i > 0}/checked: now, fellBack: false}/'
run s-checksum-not-verified $S $P "$SR" 's/if hex.EncodeToString(sum\[:\]) != m.SHA256 {/if hex.EncodeToString(sum[:]) != m.SHA256 \&\& false {/'
run s-hits-cloud-flipped $S $P "$SR" 's/\t\tif src.Cloud {/\t\tif !src.Cloud {/'
run s-stale-window $S $P "$SR" 's/ipListStaleAfter         = 72 \* time.Hour/ipListStaleAfter = 48 * time.Hour/'
run s-stale-never $S $P "$SR" 's/v.Stale = v.Loaded \&\& ref != nil \&\& s.now().Sub(\*ref) > ipListStaleAfter/v.Stale = false/'
run s-fetch-no-ua $S $P "$SR" 's/req.Header.Set("User-Agent", ua)/_ = ua/'
run s-fetch-no-conditional $S $P "$SR" 's/req.Header.Set("If-None-Match", prev.SourceETag)/_ = prev/'
run s-fetch-no-modified $S $P "$SR" 's/req.Header.Set("If-Modified-Since", prev.SourceModified)/_ = prev/'
run s-fetch-limit-off-by-one $S $P "$SR" 's/if int64(len(body)) > maxBytes {/if int64(len(body)) >= maxBytes {/'
run s-fetch-no-limit $S $P "$SR" 's/if int64(len(body)) > maxBytes {/if false {/'
run s-fetch-identity-always $S $P "$SR" 's/\tif identity {/\tif true {/'
run s-fetch-any-status $S $P "$SR" 's/return ipIntelFetched{}, fmt.Errorf("数据源返回 HTTP %d", resp.StatusCode)/return ipIntelFetched{body: nil}, nil/'

echo "survivors/bad=$survived"
