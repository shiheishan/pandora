#!/usr/bin/env bash
# 金丝雀节点内核层「端口探测标记」自测（只测自己的节点，低速、总量很小）。
# 用法：在**另一台自家机器**（来源不能是节点的认证用户，也不在永不拦截名单里）上运行：
#   TARGET_IP=<金丝雀节点公网地址> TARGET_SSH=<能登录金丝雀节点的 ssh 别名> bash canary-verify-scan.sh
# 它做的事：对节点上**没有任何服务监听**的几个端口各发起一次 TCP 连接（共约 120 次，约 4 秒），
# 然后到节点上读 nft 计数器与助手导出的 scanners.json，核对：
#   monitor 档（L4=monitor）：scan_flagged 增加、scanners.json 里出现本机来源、scan_dropped 与 deny_dropped 仍为 0；
#   enforce 档：来源被标记后新连接被丢（本脚本不改档位）。
# 不碰任何已监听的端口，不发应用层数据。运行它的机器要能 ssh 到金丝雀节点（读计数用）；不方便时可把中间的 python 段单独放到来源机、计数在节点上手工读。
set -euo pipefail
: "${TARGET_IP:?需要 TARGET_IP}" "${TARGET_SSH:?需要 TARGET_SSH}"

counters() { ssh "$TARGET_SSH" 'nft list counters table inet pandora_defense | awk "/counter/{n=\$2} /packets/{print n, \$2}"'; }

echo "== 探测前计数"; before="$(counters)"; echo "$before"

echo "== 向 6 个未监听端口各连 20 次（约 4 秒）"
python3 - "$TARGET_IP" <<'PY'
import socket, sys, time
ip = sys.argv[1]
for rnd in range(20):
    for port in (2, 7, 9, 11, 13, 17):
        s = socket.socket(); s.settimeout(0.2)
        try: s.connect((ip, port))
        except OSError: pass
        finally: s.close()
    time.sleep(0.2)
PY

sleep 5
echo "== 探测后计数"; after="$(counters)"; echo "$after"
echo "== 助手导出的标记名单"; ssh "$TARGET_SSH" 'cat /var/lib/pandora-native/defense/scanners.json'; echo
echo "== 节点日志里的防御记录（近 2 分钟）"
ssh "$TARGET_SSH" 'journalctl -u pandora-native --since "-2min" --no-pager | grep -i -E "scan|defense" | tail -5 | cut -c1-200' || true
echo "== 控制通道自检：ssh 仍可用（上面各步已证明）"
