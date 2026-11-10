#!/bin/bash
# 规则包（DEF-401/402/403：编解码、签名、匹配表、应用与断路器）变异检查：每个变异体必须被测试杀死。
source /mnt/c/Users/AUAS/.zcode/workspace/draft-5a9ca4ce-8861-4f93-a173-8463fba52177/wsl-dev.sh
# wsl-dev.sh 把 PANDORA_REPO 写死成主仓库；在 worktree 里跑要传 MUTATE_REPO=<worktree 路径>
PANDORA_REPO="${MUTATE_REPO:-$PANDORA_REPO}"
survived=0
run() { # name file sedexpr
  cd "$PANDORA_REPO/nodeapi/defrules" || exit 97
  if [ ! -f "$2" ]; then echo "MISSING  $1 ($2)"; survived=$((survived+1)); return; fi
  cp "$2" /tmp/mut.bak
  sed -i "$3" "$2"
  if cmp -s "$2" /tmp/mut.bak; then echo "$1: NO-CHANGE (bad mutant)"; survived=$((survived+1)); return; fi
  out=$(go test . -count=1 -short 2>&1 | grep -aE "^--- FAIL|^ok|^FAIL|build failed|\[build failed\]|^panic|\.go:[0-9]+:[0-9]+:" | tr '\n' ' ' | cut -c1-200)
  cp /tmp/mut.bak "$2"
  case "$out" in *"--- FAIL"*|*"panic"*) echo "KILLED   $1" ;; *) echo "SURVIVED $1 => $out"; survived=$((survived+1)) ;; esac
}
F=format.go; S=sign.go; M=matcher.go; T=table.go
run ttl-max-boundary $F 's/r.TTL > MaxTTL/r.TTL >= MaxTTL/'
run ttl-min-boundary $F 's/r.TTL < MinTTL/r.TTL <= MinTTL/'
run level-any-above-4 $F 's/r.Level != LevelTemp \&\& r.Level != LevelLong/r.Level < LevelTemp/'
run host-bits-allowed $F 's/if p.Masked() != p {/if false {/'
run v4-min-prefix $F 's/MinPrefix4   = 8/MinPrefix4   = 1/'
run v6-min-prefix $F 's/MinPrefix6   = 16/MinPrefix6   = 1/'
run v4-mapped-allowed $F 's/if a.Is4In6() || a.Zone() != "" {/if a.Zone() != "" {/'
run dup-id-allowed $F 's/if _, dup := seen\[r.ID\]; dup {/if _, dup := seen[r.ID]; dup \&\& false {/'
run id-zero-allowed $F 's/if r.ID == 0 {/if false {/'
run remove-in-snapshot $F 's/if kind != Delta {/if false {/'
run remove-with-fields $F 's/if r.Level != 0 || r.TTL != 0 || r.Reason != 0 {/if false {/'
run ttl-fraction-allowed $F 's/if r.TTL%time.Second != 0 {/if false {/'
run delta-base-loose $F 's/b.BaseSeq == 0 || b.BaseSeq >= b.Seq/b.BaseSeq == 0/'
run snapshot-base-allowed $F 's/if b.BaseSeq != 0 {/if false {/'
run seq-zero-allowed $F 's/if b.Seq == 0 {/if false {/'
run checksum-skipped $F 's#!bytes.Equal(sum.:., trailer)#!bytes.Equal(trailer, trailer) || len(sum) < 0#'
run reserved-loose $F 's/body\[6\] != 0 || body\[7\] != 0/body[6] != 0/'
run version-ignored $F 's/body\[4\] != Version/body[4] > Version/'
run count-bound-off $F 's/uint64(n)\*uint64(recordFixed+4) >/uint64(n)*0 >/'
run trailing-allowed $F 's/if len(rest) != 0 {/if len(rest) < 0 {/'
run remove-placeholder-loose $F 's/fam != 4 || bits != 0 || !allZero(raw)/fam != 4/'
run max-rules-decode $F 's/if n > MaxRules {/if n > MaxRules*2 {/'
run too-large-decode $F 's/if len(data) > MaxBundle {/if len(data) > MaxBundle*2 {/'
run magic-unchecked $F 's/string(body\[:4\]) != magic/false/'
run family-unchecked $F 's/case 6:/case 6, 5:/'
run sign-domain-dropped $S 's/msg = append(msg, signDomain...)/_ = signDomain/'
run sig-length-unchecked $S 's/len(pub) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize/false/'
run keyid-short $S 's/hex.EncodeToString(sum\[:8\])/hex.EncodeToString(sum[:4])/'
run sort-ascending $M 's/return s.v4\[i\].bits > s.v4\[j\].bits/return s.v4[i].bits < s.v4[j].bits/'
run sort6-ascending $M 's/return s.v6\[i\].bits > s.v6\[j\].bits/return s.v6[i].bits < s.v6[j].bits/'
run expiry-inclusive-v4 $M 's/ok \&\& now.Before(sl.deadline) {\n\t\t\t\treturn Match{ID: sl.id, Level: sl.level, Reason: sl.reason}, true\n\t\t\t}\n\t\t}\n\t\treturn Match{}, false\n\t}/XX/;0,/now.Before(sl.deadline)/s//!now.After(sl.deadline)/'
run unmap-dropped $M 's/a = a.Unmap()/_ = a/'
run better-level-inverted $M 's/return a.level > b.level/return a.level < b.level/'
run better-deadline-inverted $M 's/return a.deadline.After(b.deadline)/return a.deadline.Before(b.deadline)/'
run mask4-zero $M 's/if bits == 0 {\n\t\treturn 0/XX/;s/return k \&^ (1<<(32-bits) - 1)/return k \&^ (1<<(31-bits) - 1)/'
run lookup-invalid-ok $M 's/if s == nil || !a.IsValid() {/if s == nil {/'
run stale-allowed $T 's/if b.Seq <= t.seq {/if b.Seq < t.seq {/'
run base-unchecked $T 's/if b.BaseSeq != t.seq {/if b.BaseSeq > t.seq {/'
run breaker-looser $T 's/hits\*200 > len(src)/hits*100 > len(src)/'
run breaker-hits-zero $T 's/hits > 0 \&\& hits\*200 > len(src)/hits*200 >= len(src)/'
run cap-off-by-one $T 's/len(next) > MaxTableRules/len(next) >= MaxTableRules/'
run expired-kept-in-delta $T 's/if now.Before(e.Deadline) { \/\/ 到期的顺手清掉/if true {/'
run ttl-base $T 's/Deadline: now.Add(r.TTL)/Deadline: now.Add(r.TTL * 2)/'
run breaker-skipped $T 's/if br != nil {/if br != nil \&\& false {/'
run remove-count $T 's/res.Removed++/res.Removed += 2/'
run seq-not-updated $T 's/t.seq, t.rules = b.Seq, next/t.rules = next/'
echo "survivors/bad=$survived"
