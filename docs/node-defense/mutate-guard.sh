#!/bin/bash
# 防御引擎变异检查：每个变异体必须让 pdnd/kernel 的防御测试变红（KILLED）；SURVIVED 说明测试有缺口。
# 在能跑 go test 的环境里执行（WSL / Linux）：bash docs/node-defense/mutate-guard.sh
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
cd "$PANDORA_REPO/pdnd/kernel" || exit 97
RE='TestSourceGuard|TestScenarioFor|TestConnErrorFunnel|TestParseDefenseConfig|TestWatchDefenseConfig|TestOnlineDevicesEnter|TestWithHandshakeDeadline|TestDefense'
survived=0
run() { # name file sedexpr
  # 文件不存在就报错停下：否则 cp 失败、sed 建不出文件，最后一行 cp 会把上一个变异体的备份写成这个名字的新文件，之后每个变异体都「build failed」假存活。
  if [ ! -f "$2" ]; then echo "$1: MISSING FILE $2（源码挪过位置，改脚本）"; survived=$((survived+1)); return; fi
  cp "$2" /tmp/mut.bak
  sed -i "$3" "$2"
  if cmp -s "$2" /tmp/mut.bak; then echo "$1: NO-CHANGE (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test . -short -count=1 -run "$RE" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mut.bak "$2"
  case "$out" in *"--- FAIL"*) echo "KILLED   $1" ;; *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;; esac
}
run degraded-handshake-cap-off source_guard.go 's/limit = sourceHandshakeMaxDegraded/limit = sourceHandshakeMax/'
run good-exemption-off source_guard.go 's/if !e.good(now) {/if true {/'
# 等价变异体：levelOf 对认证来源已返回 0，tarpit 里的显式判断是纵深防御，行为由 TestSourceGuardTarpitSkipsAuthenticatedSource 钉住。
#run tarpit-ignores-good source_guard.go 's/if e.good(now) || e.levelOf(now) < 3 {/if e.levelOf(now) < 3 {/'
run tarpit-per-source-cap-off source_guard.go 's/e.tp >= cfg.MaxTarpitPer ||/false ||/'
run tarpit-global-cap-off source_guard.go 's/g.tarpitTotal.Load() >= int64(cfg.MaxTarpitTotal)/false/'
run tarpit-monitor-enforces source_guard.go 's/if mode == DefenseMonitor {/if false {/'
run recover-removed source_guard.go 's/g.onPanic(r)/panic(r)/; s/sl.panic(r)/panic(r)/'
run udp-not-exempt source_guard.go 's/if !valid || udp {/if !valid || (udp \&\& false) {/'
run good-ttl-zero source_guard.go 's/e.goodTill = now.Add(sourceGoodTTL)/e.goodTill = now/'
run max-sources-unbounded source_guard.go 's/s.get(key, now, cfg.MaxSources)/s.get(key, now, 1<<30)/'
run fallback-cap-off source_guard.go 's/limit = sourceFallbackMaxDegraded/limit = sourceFallbackMax/'
run fallback-token-off source_guard.go 's/if e.tokens < 1 {/if false {/'
run markgood-not-called online_devices.go 's/defaultSourceGuard.markGood(ip)/_ = ip/'
run funnel-no-signal adapter.go 's/emitSignal(ev)/_ = ev/'
run reality-gate-off transport_glue.go 's/if !defaultSourceGuard.acquireHandshake(remote, slot) {/if false {/'
run tls-gate-off inbound_tls.go 's/if !defaultSourceGuard.acquireHandshake(conn.RemoteAddr(), \&slot) {/if false {/'
run tls-tarpit-off inbound_tls.go 's/d > 0 {/d > 1<<62 {/'
run signal-weight-zero defense_signal.go 's/0, 1, 1, 0.5, 0.5, 1, 2, 5, 10, 15, 0,/0, 1, 0, 0.5, 0.5, 1, 2, 5, 10, 15, 0,/'
run reality-tarpit-off transport/reality/listener.go 's/l.host.Tarpit(raw.RemoteAddr()); d > 0 {/l.host.Tarpit(raw.RemoteAddr()); d > 1<<62 {/'
run fallback-abuse-raw-upload-off probe_fallback.go '/^			if n > probeFallbackMaxUpload/{n;s/noteFallbackAbuse(client.RemoteAddr())/_ = client/}'
run fallback-abuse-raw-download-off probe_fallback.go '/^		if n > probeFallbackMaxDownload {/{n;s/noteFallbackAbuse(client.RemoteAddr())/_ = client/}'
run fallback-abuse-upload-notifier-off probe_fallback_http.go 's/^		u.onCap()$/		_ = u.onCap/'
run fallback-abuse-download-notifier-off probe_fallback_http.go 's/^			c.onCap()$/			_ = c.onCap/'
run replay-marker-ss shadowsocks.go 's/base.MarkReplay(fmt.Errorf("shadowsocks salt replayed"))/base.MarkConnError(base.ConnErrAuth, fmt.Errorf("shadowsocks salt replayed"))/'
run replay-mapping-off defense_signal.go 's/return ScenarioReplayHit/return ScenarioAuthFail/'
run tls-garbage-mapping-off defense_signal.go 's/return ScenarioTLSGarbage/return ScenarioNone/'
run throttled-mapping-off defense_signal.go 's/return ScenarioHandshakeThrottled/return ScenarioNone/'
run reality-reject-mapping-off defense_signal.go 's/return ScenarioRealityReject/return ScenarioNone/'
run min-dwell-off source_guard.go 's/if lvl < e.peak \&\& now.Sub(e.peakAt) < sourceMinDwell {/if false {/'
run udp-signal-counts-as-tcp source_guard.go 's/^	if udp {$/	if false \&\& udp {/'
echo "survivors/bad=$survived"

# --- P8 对抗套件与混沌套件（DEF-801 / DEF-802） ---
# 这两组变异的 RE 只跑新套件，确认「扫描行为回放」与「故障降级」不是靠别的测试顺带通过的。
P8='TestAdversarial|TestChaos'
runp8() { # name file sedexpr
  if [ ! -f "$2" ]; then echo "$1: MISSING FILE $2（源码挪过位置，改脚本）"; survived=$((survived+1)); return; fi
  cp "$2" /tmp/mut8.bak
  sed -i "$3" "$2"
  if cmp -s "$2" /tmp/mut8.bak; then echo "$1: NO-CHANGE (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test . -short -count=1 -run "$P8" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mut8.bak "$2"
  case "$out" in *"--- FAIL"*) echo "KILLED   $1" ;; *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;; esac
}
runp8 p8-fp-weight-zero defense_signal.go 's/0, 1, 1, 0.5, 0.5, 1, 2, 5, 10, 15, 0, 30, 15,/0, 1, 1, 0.5, 0.5, 1, 2, 5, 10, 15, 0, 30, 0,/'
runp8 p8-synscan-weight-zero defense_signal.go 's/, 30, 15,/, 0, 15,/'
runp8 p8-multiport-never-fires source_guard.go 's/e.tagN >= sourceMultiPortTags \&\&/e.tagN > sourceMultiPortTags \&\&/'
runp8 p8-degrade-cap-off source_guard.go 's/limit = sourceHandshakeMaxDegraded/limit = sourceHandshakeMax/'
runp8 p8-level-thresholds-up source_guard.go 's/sourceDegradeFails = 30.0/sourceDegradeFails = 300.0/'
runp8 p8-reject-drops-old-table defense_rules.go 's/if err := defrules.Verify(p.pub, r.Bundle, r.Signature); err != nil {/if err := defrules.Verify(p.pub, r.Bundle, r.Signature); err != nil \&\& false {/'
runp8 p8-bridge-writes-when-failed defense_fw_run.go 's/if st.OK {/if true {/'
runp8 p8-stale-snapshot-accepted defense_fw_run.go 's/if age := now.Sub(snap.At); age > fwSnapshotStale || age < -time.Minute {/if age := now.Sub(snap.At); false \&\& age > fwSnapshotStale {/'
runp8 p8-evict-busy-entries source_guard.go 's/if !e.busy() \&\& (e.idle(now) || now.Sub(e.touched) > sourceFailHalfLife) {/if e != nil {/'
runp8 p8-monitor-nothing-counts source_guard.go 's/g.wouldTarpit.Add(1)/_ = 0/'
