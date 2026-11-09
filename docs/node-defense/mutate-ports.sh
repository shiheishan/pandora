#!/bin/bash
# 源端口规律（DEF-308）变异检查：节点采集（pdnd/kernel/defense_port.go 与上报链）、面板入账规整（service/defense.go）、
# 小时汇总写入与读取（repo）、画像评分（defprofile）。每个变异体必须被测试杀死。
# 用法：bash mutate-ports.sh [名字过滤]
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
FILTER="${1:-}"
run() { # name dir file regex expr [test dir，默认与 dir 相同]
  [ -n "$FILTER" ] && [[ "$1" != *$FILTER* ]] && return
  cd "$PANDORA_REPO/$2" || exit 97
  if [ ! -f "$3" ]; then echo "MISSING  $1 ($2/$3)"; survived=$((survived+1)); return; fi
  cp "$3" /tmp/mutp.bak
  if [[ "$5" == perl:* ]]; then perl -0pi -e "${5#perl:}" "$3"; else sed -i "$5" "$3"; fi
  if cmp -s "$3" /tmp/mutp.bak; then echo "NO-CHANGE $1 (bad mutant)"; survived=$((survived+1)); return; fi
  td="${6:-$2}"
  (cd "$PANDORA_REPO/$td" && go test . -count=1 -run "$4" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic" | tr '\n' ' ' | cut -c1-200) > /tmp/mutp.out
  out=$(cat /tmp/mutp.out)
  cp /tmp/mutp.bak "$3"
  case "$out" in
    *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;;
    *"build failed"*) echo "BADBUILD $1 => $out"; survived=$((survived+1)) ;;
    *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;;
  esac
}

# 节点：比较与取端口
K=pdnd/kernel
KR='TestPortTrack|TestAddrPort|TestDefenseWindowCarriesPortSummary|TestDefenseWindowPort'
run n-step-max-lower $K defense_port.go "$KR" 's/portSeqMaxStep = 4/portSeqMaxStep = 3/'
run n-step-max-higher $K defense_port.go "$KR" 's/portSeqMaxStep = 4/portSeqMaxStep = 5/'
run n-step-min-excludes-1 $K defense_port.go "$KR" 's/d >= 1 \&\& d <= portSeqMaxStep/d >= 2 \&\& d <= portSeqMaxStep/'
run n-step-max-exclusive $K defense_port.go "$KR" 's/d <= portSeqMaxStep/d < portSeqMaxStep/'
run n-same-becomes-step1 $K defense_port.go "$KR" 's/case d == 0:/case d == 1:/'
run n-port0-sampled $K defense_port.go "$KR" 's/\tif port == 0 {/\tif false {/'
run n-first-observation-paired $K defense_port.go "$KR" 's/if p.last != 0 \&\& p.pairs/if true \&\& p.pairs/'
run n-pairs-wraps $K defense_port.go "$KR" 's/p.pairs < \^uint32(0)/true/'
run n-last-not-updated $K defense_port.go "$KR" 's/^\tp.last = port$/\t_ = port/'
run n-udp-port-taken $K defense_port.go "$KR" 'perl:s/case \*net.UDPAddr:\n\t\treturn 0/case *net.UDPAddr:\n\t\treturn clampPort(a.Port)/'
run n-clamp-low $K defense_port.go "$KR" 's/if p < 1 || p > 65535/if p < -1 || p > 65535/'
run n-clamp-high $K defense_port.go "$KR" 's/if p < 1 || p > 65535/if p < 1 || p > 70000/'
run n-clamp-low-boundary $K defense_port.go "$KR" 's/if p < 1 || p > 65535/if p < 2 || p > 65535/'
run n-clamp-high-boundary $K defense_port.go "$KR" 's/if p < 1 || p > 65535/if p < 1 || p >= 65535/'
run n-string-addr-ignored $K defense_port.go "$KR" 'perl:s/return ap.Port\(\)/_ = ap\n\t\treturn 0/'
run n-signal-port-dropped $K source_guard.go "$KR" 's/lvl, authenticated, false, addrPort(addr), x, false)/lvl, authenticated, false, 0, x, false)/'
run n-synthetic-sampled $K source_guard.go "$KR" 's/ScenarioMultiPort, "", now, lvl, authenticated, false, 0, signalExtra{}, false)/ScenarioMultiPort, "", now, lvl, authenticated, false, addrPort(addr), signalExtra{}, false)/'
run n-record-not-observed $K defense_report.go "$KR" 's/^\t\tb.ports.observe(port)$/\t\t_ = port/'
run n-drain-pairs-swapped $K defense_report.go "$KR" 's/PortPairs: v.ports.pairs,/PortPairs: v.ports.same,/'
run n-drain-same-swapped $K defense_report.go "$KR" 's/PortSame: v.ports.same,/PortSame: v.ports.seq,/'
run n-drain-seq-swapped $K defense_report.go "$KR" 's/PortSeq: v.ports.seq,/PortSeq: v.ports.same,/'
run n-drain-ports-dropped $K defense_report.go "$KR" '/PortPairs: v.ports.pairs, PortSame/d'
NR='TestDefenseReportCarriesPortSummary'
run n-wire-pairs-swapped pdnd/node defense_report.go "$NR" 's/PortPairs:     b.PortPairs,/PortPairs:     b.PortSame,/'
run n-wire-same-swapped pdnd/node defense_report.go "$NR" 's/PortSame:      b.PortSame,/PortSame:      b.PortSeq,/'
run n-wire-seq-swapped pdnd/node defense_report.go "$NR" 's/PortSeq:       b.PortSeq,/PortSeq:       b.PortPairs,/'

# 面板：传输层转换
run g-pairs-dropped panel/internal/module/node/wire convert.go 'TestSessionDefenseReportReachesBackend' 's/PortPairs: b.GetPortPairs(), //' panel/internal/module/node/grpc
run g-same-swapped panel/internal/module/node/wire convert.go 'TestSessionDefenseReportReachesBackend' 's/PortSame: b.GetPortSame()/PortSame: b.GetPortSeq()/' panel/internal/module/node/grpc
run g-seq-swapped panel/internal/module/node/wire convert.go 'TestSessionDefenseReportReachesBackend' 's/PortSeq: b.GetPortSeq()/PortSeq: b.GetPortSame()/' panel/internal/module/node/grpc

# 面板：入账规整与合并
S=panel/internal/module/node/service
SR='TestMergePortSummary|TestPortSummaryReachesProfilePG|TestHourlyPortConstraintPG'
run s-pairs-no-minus-one $S defense.go "$SR" 's/uint32(cnt-1)/uint32(cnt)/'
run s-pairs-minus-two $S defense.go "$SR" 's/uint32(cnt-1)/uint32(cnt-2)/'
run s-same-unclamped $S defense.go "$SR" 's/min(b.PortSame, uint32(pairs))/b.PortSame/'
run s-seq-clamped-to-pairs $S defense.go "$SR" 's/min(b.PortSeq, uint32(pairs-same))/min(b.PortSeq, uint32(pairs))/'
run s-seq-unclamped $S defense.go "$SR" 's/min(b.PortSeq, uint32(pairs-same))/b.PortSeq/'
run s-merge-pairs-replaced $S defense.go "$SR" 's/row.PortPairs = int32(min(int64(row.PortPairs)+int64(pairs), defenseMaxCount))/row.PortPairs = pairs/'
run s-merge-same-replaced $S defense.go "$SR" 's/row.PortSame = int32(min(int64(row.PortSame)+int64(same), defenseMaxCount))/row.PortSame = same/'
run s-merge-seq-replaced $S defense.go "$SR" 's/row.PortSeq = int32(min(int64(row.PortSeq)+int64(seq), defenseMaxCount))/row.PortSeq = seq/'
run s-merge-pairs-unclamped $S defense.go "$SR" 's/int64(pairs), defenseMaxCount))/int64(pairs), 1<<40))/'
run s-final-seq-align-dropped $S defense.go "$SR" '/row.PortSeq = min(row.PortSeq, row.PortPairs-row.PortSame)/d'
run s-new-row-ports-dropped $S defense.go "$SR" '/PortPairs: pairs, PortSame: same, PortSeq: seq,/d'
run s-profile-ports-dropped $S defense_profile.go "$SR" '/PortPairs: r.PortPairs, PortSame: r.PortSame, PortSeq: r.PortSeq,/d'

# 面板：小时汇总写入与读取
R=panel/internal/module/node/repo
run r-hourly-pairs-not-accumulated $R defense.go "$SR" 's/= h.port_pairs + EXCLUDED.port_pairs/= EXCLUDED.port_pairs/' $S
run r-hourly-same-not-accumulated $R defense.go "$SR" 's/= h.port_same + EXCLUDED.port_same/= EXCLUDED.port_same/' $S
run r-hourly-seq-not-accumulated $R defense.go "$SR" 's/= h.port_seq + EXCLUDED.port_seq/= EXCLUDED.port_seq/' $S
run r-hourly-same-not-written $R defense.go "$SR" 's/sum(c.port_same)::bigint, sum(c.port_seq)::bigint/0::bigint, sum(c.port_seq)::bigint/' $S
run r-hourly-pairs-not-written $R defense.go "$SR" 's/sum(c.port_pairs)::bigint, /0::bigint, /' $S
run r-read-pairs-dropped $R defense_profile.go "$SR" 's/sum(port_pairs)::bigint AS port_pairs/0::bigint AS port_pairs/' $S
run r-read-same-dropped $R defense_profile.go "$SR" 's/sum(port_same)::bigint AS port_same/0::bigint AS port_same/' $S

# 面板：画像评分
P=panel/internal/pkg/defprofile
PR='TestPort|TestThresholdBoundaries|TestProfileTraces|TestEvidenceLadder'
run p-fixed-min-lower $P score.go "$PR" 's/portFixedMinPairs = 8/portFixedMinPairs = 7/'
run p-fixed-min-higher $P score.go "$PR" 's/portFixedMinPairs = 8/portFixedMinPairs = 9/'
run p-fixed-percent-lower $P score.go "$PR" 's/portFixedPercent  = 80/portFixedPercent  = 79/'
run p-fixed-percent-higher $P score.go "$PR" 's/portFixedPercent  = 80/portFixedPercent  = 81/'
run p-fixed-points $P score.go "$PR" 's/portFixedPoints   = 15/portFixedPoints   = 14/'
run p-seq-min-lower $P score.go "$PR" 's/portSeqMinPairs   = 20/portSeqMinPairs   = 19/'
run p-seq-min-higher $P score.go "$PR" 's/portSeqMinPairs   = 20/portSeqMinPairs   = 21/'
run p-seq-percent-lower $P score.go "$PR" 's/portSeqPercent    = 80/portSeqPercent    = 79/'
run p-seq-percent-higher $P score.go "$PR" 's/portSeqPercent    = 80/portSeqPercent    = 81/'
run p-seq-points $P score.go "$PR" 's/portSeqPoints     = 8/portSeqPoints     = 9/'
run p-fixed-min-boundary $P score.go "$PR" 's/f.PortPairs >= portFixedMinPairs/f.PortPairs > portFixedMinPairs/'
run p-fixed-ratio-boundary $P score.go "$PR" 's/f.PortSame\*100 >= f.PortPairs\*portFixedPercent/f.PortSame*100 > f.PortPairs*portFixedPercent/'
run p-seq-min-boundary $P score.go "$PR" 's/f.PortPairs >= portSeqMinPairs/f.PortPairs > portSeqMinPairs/'
run p-seq-ratio-boundary $P score.go "$PR" 's/f.PortSeq\*100 >= f.PortPairs\*portSeqPercent/f.PortSeq*100 > f.PortPairs*portSeqPercent/'
run p-fixed-uses-seq $P score.go "$PR" 's/f.PortSame\*100 >= f.PortPairs\*portFixedPercent/f.PortSeq*100 >= f.PortPairs*portFixedPercent/'
run p-seq-uses-same $P score.go "$PR" 's/f.PortSeq\*100 >= f.PortPairs\*portSeqPercent/f.PortSame*100 >= f.PortPairs*portSeqPercent/'
run p-pairs-not-accumulated $P profile.go "$PR" 's/f.PortPairs += max(h.PortPairs, 0)/f.PortPairs = max(h.PortPairs, 0)/'
run p-same-not-accumulated $P profile.go "$PR" 's/f.PortSame += max(h.PortSame, 0)/f.PortSame = max(h.PortSame, 0)/'
run p-seq-not-accumulated $P profile.go "$PR" 's/f.PortSeq += max(h.PortSeq, 0)/f.PortSeq = max(h.PortSeq, 0)/'
run p-negative-not-floored $P profile.go "$PR" 's/f.PortSeq += max(h.PortSeq, 0)/f.PortSeq += h.PortSeq/'
run p-negative-pairs-not-floored $P profile.go "$PR" 's/f.PortPairs += max(h.PortPairs, 0)/f.PortPairs += h.PortPairs/'

echo "survivors/bad: $survived"
