#!/bin/bash
# DEF-601 取样：在两个网络命名空间里让 nmap（扫描工具）与 curl、openssl（正常客户端）各向一个只会把收到的第一条 TLS 记录
# 存成十六进制的监听器发起 TLS 连接，得到真实的 ClientHello 字节，用作 pdnd/internal/tlsfp 的测试向量与扫描器指纹集的依据。
# 用法：capture-scanner-hello.sh <输出目录>（root，需要 nmap、curl、openssl、python3、ip）。每个工具产出 <工具名>-<序号>.hex。
set -u
OUT="${1:?用法：capture-scanner-hello.sh <输出目录>}"
VIC=10.77.0.1
ATT=10.77.0.2
mkdir -p "$OUT"
cleanup() {
  [ -n "${LPID:-}" ] && kill "$LPID" 2>/dev/null
  ip netns del vic 2>/dev/null; ip netns del att 2>/dev/null
  ip link del vv 2>/dev/null
}
trap cleanup EXIT
cleanup
ip netns add vic; ip netns add att
ip link add vv type veth peer name va
ip link set vv netns vic; ip link set va netns att
ip netns exec vic ip addr add $VIC/24 dev vv; ip netns exec vic ip link set vv up; ip netns exec vic ip link set lo up
ip netns exec att ip addr add $ATT/24 dev va; ip netns exec att ip link set va up; ip netns exec att ip link set lo up

# 监听器：每条连接读完第一条 TLS 记录（5 字节头 + 长度），写成 <当前工具名>-<序号>.hex，然后断开。当前工具名从 $OUT/.tool 读。
ip netns exec vic python3 - "$OUT" <<'PY' &
import socket, sys, threading, os
out = sys.argv[1]
count = {}
lock = threading.Lock()
def handle(c):
    c.settimeout(3)
    try:
        hdr = b''
        while len(hdr) < 5:
            d = c.recv(5 - len(hdr))
            if not d: return
            hdr += d
        if hdr[0] != 0x16: return
        n = int.from_bytes(hdr[3:5], 'big')
        body = b''
        while len(body) < n:
            d = c.recv(n - len(body))
            if not d: break
            body += d
        try: tool = open(os.path.join(out, '.tool')).read().strip()
        except Exception: tool = 'unknown'
        with lock:
            count[tool] = count.get(tool, 0) + 1
            k = count[tool]
        open(os.path.join(out, '%s-%d.hex' % (tool, k)), 'w').write((hdr + body).hex() + '\n')
    except Exception:
        pass
    finally:
        c.close()
s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(('0.0.0.0', 443)); s.listen(256)
while True:
    c, _ = s.accept()
    threading.Thread(target=handle, args=(c,), daemon=True).start()
PY
LPID=$!
sleep 1
A="ip netns exec att"
tool() { echo "$1" > "$OUT/.tool"; }

tool nmap-ssl-cert;   $A nmap -Pn -n -p 443 --script ssl-cert $VIC >/dev/null 2>&1
tool nmap-enum;       $A timeout 40 nmap -Pn -n -p 443 --script ssl-enum-ciphers $VIC >/dev/null 2>&1
# masscan 没有取样：它默认只做 SYN 扫描，不主动发 ClientHello（--banners 对一个不先开口的 TLS 服务也一个字节都不发，
# 已在这个实验室里试过：监听器只看到连接、没有数据）。所以 masscan 不会出现在 TLS 指纹里，由 DEF-308 与 P5 的 SYN 路径覆盖。
# 环境里有代理变量（HTTPS_PROXY）时 curl 会走代理而不是直连，所以显式不用代理
tool curl;            $A curl -sk --noproxy '*' --max-time 3 "https://$VIC/" >/dev/null 2>&1
tool openssl;         echo | $A timeout 5 openssl s_client -connect $VIC:443 >/dev/null 2>&1
tool openssl-tls12;   echo | $A timeout 5 openssl s_client -tls1_2 -connect $VIC:443 >/dev/null 2>&1
rm -f "$OUT/.tool"
ls "$OUT"
