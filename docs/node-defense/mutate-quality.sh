#!/bin/bash
# 防御数据质量一批（2026-11-09）的变异检查：基础设施折桶、PROXY protocol、REALITY 子原因、凭据基数。
# 每个变异体必须让 kernel/defense_quality_test.go 变红（KILLED）；SURVIVED 说明测试有缺口。
# 在能跑 go test 的环境里执行（WSL / Linux）：bash docs/node-defense/mutate-quality.sh
# 在 worktree 里跑：MUTATE_REPO=/mnt/c/.../worktrees/<名字> bash docs/node-defense/mutate-quality.sh
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
cd "${MUTATE_REPO:-$PANDORA_REPO}/pdnd/kernel" || exit 97
RE='TestDefenseConfigInfrastructureAndProxyFrom|TestInfrastructureSourcesFoldIntoOneBucket|TestSignalExtraOfErrorChain|TestBucketDistinctCredentialsAndDetail|TestTrojanAuthFailCountsDistinctCredentials|TestRealityRejectDetailReachesBucket|TestProxyProtocol|TestProxyConn|TestDefenseBucketFieldsAreWhitelisted'
survived=0
run() { # name file sedexpr
  cp "$2" /tmp/mutq.bak
  sed -i "$3" "$2"
  if cmp -s "$2" /tmp/mutq.bak; then echo "$1: NO-CHANGE (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test . -short -count=1 -run "$RE" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mutq.bak "$2"
  case "$out" in *"--- FAIL"*) echo "KILLED   $1" ;; *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;; esac
}
# A1 基础设施折桶
run infra-fold-off source_guard.go 's/if p, ok := cfg.infrastructurePrefix(key); ok {/if p, ok := cfg.infrastructurePrefix(key); ok \&\& false {/'
run infra-flag-off defense_report.go 's/Infrastructure: v.infrastructure/Infrastructure: false/'
run infra-not-neverblocked defense_rules.go 's/if _, ok := cfg.infrastructurePrefix(a); ok {/if _, ok := cfg.infrastructurePrefix(a); ok \&\& false {/'
run infra-proxyfrom-not-infra defense_config.go 's/return prefixOf(addr, c.ProxyProtocolFrom)/return netip.Prefix{}, false/'
run infra-parse-limit-off defense_config.go 's/if len(raw) > maxNeverBlock {/if false {/'
# A2 PROXY protocol
run proxy-trust-everyone accept_proxyproto.go 's/_, ok = prefixOf(a.Unmap().WithZone(""), cfg.ProxyProtocolFrom)/_, ok = prefixOf(a.Unmap().WithZone(""), cfg.ProxyProtocolFrom); ok = true/'
run proxy-remote-not-rewritten accept_proxyproto.go 's/pc.remote = src/_ = src/'
run proxy-local-rewrites accept_proxyproto.go 's/if h.Command.IsProxy() {/if true {/'
run proxy-bad-header-served accept_proxyproto.go 's/^	case err != nil:$/	case err != nil \&\& false:/'
run proxy-no-rules-on-real-addr accept_proxyproto.go 's/if denyBySourceRules(wrapped) {/if false {/'
run proxy-pending-cap-off accept_proxyproto.go 's/if proxyPending.Add(1) > proxyPendingMax {/if false {/'
run proxy-missing-header-closed accept_proxyproto.go '/ErrNoProxyProtocol/,/return pc, nil/ s/^		return pc, nil$/		return nil, err/'
run proxy-accept-loop-skips accept_loop.go 's/if proxyProtocolTrusted(conn, CurrentDefenseConfig()) {/if false {/'
run proxy-transparent-with-buffered accept_proxyproto.go 's/if c.r.Buffered() != 0 {/if false {/'
# A3 REALITY 子原因
run reality-sni-detail-auth ../internal/reality/handoff.go 's/Detail: RejectSNI/Detail: RejectAuth/'
run reality-nottls-detail-auth ../internal/reality/handoff.go 's/Detail: RejectNotTLS/Detail: RejectAuth/'
run detail-not-in-key defense_report.go 's/detail: x.detail/detail: 0/'
run detail-not-extracted defense_signal.go 's/x.detail = uint8(rejected.Detail)/x.detail = 0/'
# A4 凭据基数
run cred-not-recorded defense_report.go 's/if x.hasCred {/if false {/'
run cred-set-no-dedup defense_report.go 's/^		if s.h\[i\] == h {$/		if false {/'
run cred-set-cap-off defense_report.go 's/if s.n < credSetMax {/if true {/'
run cred-not-extracted defense_signal.go 's/x.cred, x.hasCred = attempt.Hash(), true/_ = attempt/'
run cred-trojan-plain-auth trojan.go 's/base.MarkAuthAttempt(errTrojanUserRejected, proof\[:56\])/base.MarkConnError(base.ConnErrAuth, errTrojanUserRejected)/'
run cred-hash-constant base/connerror.go 's/return uint16(v ^ (v >> 16) ^ (v >> 32) ^ (v >> 48))/return uint16(v \& 0)/'
echo "survivors/bad=$survived"
