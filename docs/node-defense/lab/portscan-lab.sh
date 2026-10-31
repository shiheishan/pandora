#!/bin/bash
# DEF-501 spike lab: two network namespaces on veth, victim has nft rules, att runs nmap / masscan / legit clients.
# usage: lab-scan.sh <variant> <scenario>
#   variant : v0 (counter only) | v1 (dynamic set, input hook) | v2 (dynamic set, prerouting raw) | v3 (NFLOG + tcpdump consumer)
#   scenario: nmap | masscan | slow | legit
# must run as root. prints one RESULT line.
VIC=10.77.0.1
ATT=10.77.0.2
variant="$1"; scen="$2"

cleanup() {
  [ -n "$LPID" ] && kill $LPID 2>/dev/null
  [ -n "$TPID" ] && kill $TPID 2>/dev/null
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
ip netns exec vic sysctl -qw net.ipv4.tcp_syncookies=0 net.core.somaxconn=4096 >/dev/null

# listeners on the two served ports
ip netns exec vic python3 - <<'PY' &
import socket, threading
def serve(p):
    s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(('0.0.0.0', p)); s.listen(4096)
    while True:
        c, _ = s.accept(); c.close()
for p in (443, 8443):
    threading.Thread(target=serve, args=(p,), daemon=True).start()
threading.Event().wait()
PY
LPID=$!
sleep 1

N="ip netns exec vic nft"
$N add table inet sg
$N add set inet sg served '{ type inet_service; elements = { 443, 8443 } }'
$N add set inet sg scanners '{ type ipv4_addr; flags dynamic,timeout; timeout 10m; }'
$N add set inet sg fast '{ type ipv4_addr; flags dynamic,timeout; timeout 1m; }'
$N add set inet sg slow '{ type ipv4_addr; flags dynamic,timeout; timeout 10m; }'
UNSERVED='tcp flags & (syn|ack) == syn tcp dport != @served'
case $variant in
  v0)
    $N add counter inet sg syns
    $N add chain inet sg in '{ type filter hook input priority -10; }'
    $N add rule inet sg in tcp flags \& \(syn\|ack\) == syn counter name syns
    ;;
  v1|v2)
    hook='hook input priority -10'; [ $variant = v2 ] && hook='hook prerouting priority -300'
    $N add counter inet sg syns
    $N add chain inet sg in "{ type filter $hook; }"
    $N add rule inet sg in tcp flags \& \(syn\|ack\) == syn counter name syns
    $N add rule inet sg in $UNSERVED add @fast '{ ip saddr limit rate over 10/second burst 20 packets }' add @scanners '{ ip saddr }'
    $N add rule inet sg in $UNSERVED add @slow '{ ip saddr limit rate over 20/minute burst 20 packets }' add @scanners '{ ip saddr }'
    ;;
  v3)
    $N add counter inet sg syns
    $N add chain inet sg in '{ type filter hook input priority -10; }'
    $N add rule inet sg in tcp flags \& \(syn\|ack\) == syn counter name syns
    $N add rule inet sg in $UNSERVED log group 5 snaplen 64 queue-threshold 64
    ip netns exec vic tcpdump -i nflog:5 -nn -q -w /dev/null 2>/tmp/tcpdump.err &
    TPID=$!
    sleep 1
    ;;
esac

cpu() { awk '/^cpu /{print $2+$3+$4+$7+$8}' /proc/stat; }
flagged_at=""
watch_flag() { # poll until ATT shows up in scanners; echo seconds
  local t0=$1
  while true; do
    if $N get element inet sg scanners "{ $ATT }" >/dev/null 2>&1; then
      echo $(awk -v a="$(date +%s.%N)" -v b="$t0" 'BEGIN{printf "%.2f", a-b}'); return
    fi
    sleep 0.05
  done
}

c0=$(cpu); t0=$(date +%s.%N)
if [ -z "$NOWATCH" ] && { [ "$variant" = v1 ] || [ "$variant" = v2 ]; }; then
  ( watch_flag $t0 > /tmp/flagtime ) & WPID=$!
fi
case $scen in
  nmap)
    ip netns exec att nmap -sS -n -Pn -p1-65535 --min-rate 2000 $VIC >/tmp/nmap.out 2>&1
    extra="nmap_open=$(grep -c '/tcp *open' /tmp/nmap.out)"
    ;;
  masscan)
    MAC=$(ip netns exec vic cat /sys/class/net/vv/address)
    timeout 8 ip netns exec att masscan -p1-65535 $VIC --rate 300000 --retries 100 --wait 1 --router-mac $MAC --source-ip $ATT -e va >/tmp/masscan.out 2>&1
    extra="masscan_8s_capped"
    ;;
  slow)
    ip netns exec att nmap -sS -n -Pn -p1-120 --max-rate 3 --min-rate 3 $VIC >/tmp/nmap.out 2>&1
    extra="slow_ports=120"
    ;;
  legit)
    ip netns exec att python3 - <<'PY' >/tmp/legit.out
import socket, time
ok = fail = 0
t0 = time.time()
# 3000 connections to served ports at ~100/s, plus a client that fat-fingers 3 closed ports
for i in range(3000):
    try:
        s = socket.create_connection(('10.77.0.1', 443 if i % 2 else 8443), timeout=2); s.close(); ok += 1
    except Exception:
        fail += 1
    if i % 100 == 0:
        time.sleep(0.5)
for p in (80, 8080, 22):
    try: socket.create_connection(('10.77.0.1', p), timeout=1)
    except Exception: pass
print("legit_ok=%d legit_fail=%d secs=%.1f" % (ok, fail, time.time() - t0))
PY
    extra=$(cat /tmp/legit.out)
    ;;
esac
t1=$(date +%s.%N); c1=$(cpu)
sleep 1
[ -n "$WPID" ] && kill $WPID 2>/dev/null
syns=$($N list counter inet sg syns 2>/dev/null | grep -oE 'packets [0-9]+' | awk '{print $2}')
flagged=no; $N get element inet sg scanners "{ $ATT }" >/dev/null 2>&1 && flagged=yes
ft=""; [ -s /tmp/flagtime ] && ft=$(cat /tmp/flagtime); rm -f /tmp/flagtime
drops=""; [ $variant = v3 ] && { kill -INT $TPID 2>/dev/null; sleep 1; drops=$(grep -aE 'dropped by kernel|captured' /tmp/tcpdump.err | tr '\n' ' '); TPID=""; }
echo "RESULT variant=$variant scen=$scen secs=$(awk -v a=$t1 -v b=$t0 'BEGIN{printf "%.1f", a-b}') syns=$syns cpu_jiffies=$((c1-c0)) flagged=$flagged flag_after_s=${ft:-na} $extra $drops"
