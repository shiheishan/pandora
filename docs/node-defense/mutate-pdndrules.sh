#!/bin/bash
# 节点侧规则执行（DEF-404：验签/公钥钉住/断路器接线/accept 后丢弃/never-block）变异检查：每个变异体必须被测试杀死。
# 只跑相关用例（-run），整包的 kernel 测试要几分钟，逐个变异体跑不起。
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
KRE='Rules|NeverBlock|DenyBySource|AcceptLoopDrops|StatsCarryRule|AuthenticatedIPv6|HighestLevel|BreakerIgnores|ObserveOnly'
NRE='DefenseRules|StatsToProto'
run() { # name file sedexpr [pkg]
  local pkg="${4:-kernel}" re="$KRE"
  [ "$pkg" = node ] && re="$NRE"
  cd "$PANDORA_REPO/pdnd/$pkg" || exit 97
  if [ ! -f "$2" ]; then echo "MISSING  $1 ($2)"; survived=$((survived+1)); return; fi
  cp "$2" /tmp/mut.bak
  sed -i "$3" "$2"
  if cmp -s "$2" /tmp/mut.bak; then echo "$1: NO-CHANGE (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(timeout 300 go test . -count=1 -run "$re" 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic|\.go:[0-9]+:[0-9]+:" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mut.bak "$2"
  case "$out" in *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;; *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;; esac
}
for pkg in kernel node; do re="$KRE"; [ "$pkg" = node ] && re="$NRE"; cd "$PANDORA_REPO/pdnd/$pkg" || exit 97; if ! go test . -count=1 -run "$re" >/tmp/mut.base 2>&1; then echo "BASELINE FAILS ($pkg)"; tail -20 /tmp/mut.base; exit 1; fi; done
R=defense_rules.go; C=defense_config.go; A=accept_loop.go; P=defense_report.go
run pubkey-len-unchecked $R 's/len(r.PublicKey) != ed25519.PublicKeySize/false/'
run keyid-unchecked $R 's/r.KeyID != "" \&\& r.KeyID != defrules.KeyID(r.PublicKey)/false/'
run keychange-allowed $R 's/p != nil \&\& p.pub != nil \&\& !p.pub.Equal/p != nil \&\& false \&\& !p.pub.Equal/'
run nokey-allowed $R 's/if len(r.PublicKey) == 0 {/if false {/'
run pin-not-published $R '0,/panelRuleSets\[consumer\] = p/s//_ = p/'
run verify-skipped $R 's/if err := defrules.Verify(p.pub, r.Bundle, r.Signature); err != nil {/if err := error(nil); err != nil {/'
run breaker-removed $R 's/defrules.AuthBreaker{Sources: goodSourceList}/nil/'
run empty-bundle-applies $R 's/if len(r.Bundle) == 0 {/if false {/'
run stale-counted $R 's/err != nil \&\& !errors.Is(err, defrules.ErrStale)/err != nil/'
run reject-uncounted $R 's/rulesRejected.Add(1)/_ = 1/'
run trips-uncounted $R 's/ruleBreakerTrips.Add(1)/_ = 1/'
# forget-no-publish 已删：ForgetPanelRules 自 1f64510f 起只在 defense_helpers_test.go 给测试用。
run stats-seq-wrong $R 's/seq = p.table.Seq()/seq = 0/'
run stats-active-first-only $R 's/n += p.table.Current().Len()/n = p.table.Current().Len()/'
run good-expiry-ignored $R '/^func (g \*sourceGuard) goodSources/,/^}/s/if e.good(now) {/if e.good(now) || true {/'
run isgood-always-false $R 's/return e != nil \&\& e.good(now)/return e != nil \&\& e.good(now) \&\& false/'
run isgood-key-raw $R '/^func (g \*sourceGuard) isGood/,/^}/s/key := normalizeKey(a)/key := a/'
run never-loopback $R 's/a.IsLoopback() || //'
run never-private $R 's/a.IsPrivate() || //'
run never-linklocal $R 's/a.IsLinkLocalUnicast() || //'
run never-unspecified $R 's/a.IsUnspecified() || //'
run never-multicast $R 's/a.IsMulticast() || a.IsInterfaceLocalMulticast()/false/'
run never-unmap $R '/^func neverBlocked/,/^}/s/a = a.Unmap()/_ = a/'
run never-cfg-ignored $R 's/if p.Contains(a) {/if p.Contains(a) \&\& false {/'
run remote-unmap base/connerror.go 's/return a.Unmap().WithZone(""), true/return a, true/'
# no-tables-not-short（去掉 len(*tabs)==0 的快速返回）是等价变异：行为不变，只多一次 defer 与 time.Now，不在这里验证。
run recover-sets-deny $R 's/deny = false$/deny = true/'
run mode-off-enforces $R 's/if mode == DefenseOff {/if false {/'
run monitor-drops $R 's/if mode == DefenseMonitor {/if false {/'
run monitor-uncounted $R 's/wouldRuleDrop.Add(1)/_ = 1/'
run drop-uncounted $R 's/ruleDrops.Add(1)/_ = 1/'
run never-skipped $R 's/if neverBlocked(addr, cfg) || defaultSourceGuard.isGood(addr) {/if false {/'
run good-skipped $R 's/neverBlocked(addr, cfg) || defaultSourceGuard.isGood(addr)/neverBlocked(addr, cfg)/'
run level-wrong $R 's/cfg.effective(int(best.Level))/cfg.effective(int(best.Level) - 1)/'
run observe-ignored $R 's/if mode == DefenseEnforce && best.Reason&defrules.ReasonObserve != 0 {/if false {/'
run outrank-level-inverted $R 's/return a.Level > b.Level/return a.Level < b.Level/'
run outrank-observe-ignored $R 's/return b.Reason&defrules.ReasonObserve != 0 && a.Reason&defrules.ReasonObserve == 0/return false/'
run outrank-observe-inverted $R 's/return b.Reason&defrules.ReasonObserve != 0 && a.Reason&defrules.ReasonObserve == 0/return a.Reason\&defrules.ReasonObserve != 0 \&\& b.Reason\&defrules.ReasonObserve == 0/'
run accept-hook-removed $A 's/if denyBySourceRules(conn) {/if false {/'
run accept-no-close $A '/if denyBySourceRules(conn) {/,/}/s/_ = conn.Close()/_ = conn/'
run nb-max $C 's/maxNeverBlock = 256/maxNeverBlock = 100000/'
run nb-not-masked $C 's/out = append(out, p.Masked())/out = append(out, p)/'
run nb-single-addr $C 's/p, err = netip.PrefixFrom(a, a.BitLen()), nil/p, err = netip.PrefixFrom(a, 0), nil/'
run stats-seq $P 's/AppliedRulesSeq: ruleSeq,/AppliedRulesSeq: ruleSeq * 0,/'
run stats-active $P 's/RulesActive:     ruleActive,/RulesActive: ruleActive * 0,/'
run stats-drops $P 's/RuleDrops:       ruleDrops.Load(),/RuleDrops: 0,/'
run stats-would $P 's/WouldRuleDrop:   wouldRuleDrop.Load(),/WouldRuleDrop: 0,/'
run stats-rejected $P 's/RulesRejected:   rulesRejected.Load(),/RulesRejected: 0,/'
run stats-trips $P 's/BreakerTrips:    ruleBreakerTrips.Load(),/BreakerTrips: 0,/'
N=defense_report.go
run node-negotiation $N '/^func (s \*Server) onDefenseRules/,/^}/s/!s.defenseNegotiated || //' node
run node-consumer-wrong $N 's/dc.ApplyPanelRules(s.serverID,/dc.ApplyPanelRules("x",/' node
run node-bundle-dropped $N 's/Bundle: d.GetBundle(), Signature/Bundle: nil, Signature/' node
run node-pubkey-dropped $N 's/PublicKey: d.GetPublicKey(),/PublicKey: nil,/' node
run node-proto-drops $N 's/RuleDrops:       st.RuleDrops,/RuleDrops: 0,/' node
run node-proto-seq $N 's/AppliedRulesSeq: st.AppliedRulesSeq,/AppliedRulesSeq: 0,/' node
run node-proto-active $N 's/RulesActive:     st.RulesActive,/RulesActive: 0,/' node
run node-proto-would $N 's/WouldRuleDrop:   st.WouldRuleDrop,/WouldRuleDrop: 0,/' node
run node-proto-rejected $N 's/RulesRejected:   st.RulesRejected,/RulesRejected: 0,/' node
run node-proto-trips $N 's/BreakerTrips:    st.BreakerTrips,/BreakerTrips: 0,/' node
echo "survived=$survived"
