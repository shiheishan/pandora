#!/bin/bash
# DEF-501：同一个 masscan 8 秒洪峰在四种规则下的每百万 SYN 的 CPU 刻度数（含攻击端自己的开销，只看相对差）。
# 用法（root，需要 nft、nmap、masscan、tcpdump、python3）：bash portscan-lab-cpu.sh
export NOWATCH=1
dir="$(cd "$(dirname "$0")" && pwd)"
for rep in 1 2 3; do
  for v in v0 v1 v2 v3; do
    bash "$dir/portscan-lab.sh" $v masscan 2>&1 | grep -a RESULT | awk '{split($5,a,"=");split($6,b,"=");printf "%s %s syns=%s cpu=%s jiffies_per_Msyn=%.0f\n",$2,$7,a[2],b[2],b[2]/(a[2]/1e6)}'
  done
done
