#!/bin/bash
# DEF-502 端到端（本机 WSL 或任意 Linux 机，root，需要 systemd、nft、Go）：装三个单元、起 path，写规则文件看助手应用、坏文件被拒、表被删后恢复；结束时清理。
# 会在本机建 /var/lib/pandora-native、/usr/local/bin/pandora-native 和 /etc/systemd/system/pandora-native-defense.*，结束时删除；已存在这些路径的机器不要跑。
REPO="${1:?用法：defense-helper-e2e.sh <仓库根目录，WSL 路径>}"
REL="$REPO/pdnd/release"
cleanup() {
  systemctl stop pandora-native-defense.path pandora-native-defense.timer pandora-native-defense.service 2>/dev/null
  nft delete table inet pandora_defense 2>/dev/null
  rm /etc/systemd/system/pandora-native-defense.service /etc/systemd/system/pandora-native-defense.path /etc/systemd/system/pandora-native-defense.timer /usr/local/bin/pandora-native 2>/dev/null
  rm -r /var/lib/pandora-native /var/lib/pandora-native-defense 2>/dev/null
  systemctl daemon-reload
}
trap cleanup EXIT
set -e
cd "$REPO/pdnd" && go build -o /usr/local/bin/pandora-native .
cp "$REL"/pandora-native-defense.service "$REL"/pandora-native-defense.path "$REL"/pandora-native-defense.timer /etc/systemd/system/
# 仓库在 Windows 挂载上时 cp 会带上执行位，systemd 会为此告警；真实安装器是 0644（pdnd_install.sh.tmpl），这里对齐。
chmod 0644 /etc/systemd/system/pandora-native-defense.service /etc/systemd/system/pandora-native-defense.path /etc/systemd/system/pandora-native-defense.timer
mkdir -p /var/lib/pandora-native/defense && chown nobody:nogroup /var/lib/pandora-native/defense
systemctl daemon-reload
echo "== verify"; systemd-analyze verify /etc/systemd/system/pandora-native-defense.service /etc/systemd/system/pandora-native-defense.path /etc/systemd/system/pandora-native-defense.timer 2>&1 | head
echo "== security"; systemd-analyze security pandora-native-defense.service --no-pager 2>&1 | tail -3
systemctl start pandora-native-defense.path
write_rules() { runuser -u nobody -- bash -c "umask 077; cat > /var/lib/pandora-native/defense/rules.tmp && mv /var/lib/pandora-native/defense/rules.tmp /var/lib/pandora-native/defense/rules.json" ; }
echo '{"version":1,"seq":1,"enabled":true,"served_ports":[443],"scan":{"enabled":true,"fast_rate":10,"fast_burst":20,"slow_per_min":20,"slow_burst":20,"ttl_sec":600,"drop":false},"never_block":["203.0.113.0/24"],"deny":[{"prefix":"198.51.100.0/24","expires_unix":'$(( $(date +%s) + 600 ))'}]}' | write_rules
for i in $(seq 1 40); do [ -s /var/lib/pandora-native/defense/status.json ] && break; sleep 0.25; done
echo "== status after first write"; cat /var/lib/pandora-native/defense/status.json
ls -l /var/lib/pandora-native/defense/ /var/lib/pandora-native-defense/
nft list table inet pandora_defense | grep -E "203.0.113|198.51.100|elements" | head -5
echo '{"version":1,"seq":2,"enabled":true,"served_ports":[443],"scan":{"enabled":true,"fast_rate":10,"fast_burst":20,"slow_per_min":20,"slow_burst":20,"ttl_sec":600,"drop":false},"never_block":[],"deny":[]}' | write_rules
for i in $(seq 1 40); do grep -q '"seq":2' /var/lib/pandora-native/defense/status.json && break; sleep 0.25; done
echo "== status after second write"; cat /var/lib/pandora-native/defense/status.json
echo "== bad file"
echo '{"version":1,"enabled":true,"served_ports":[443],"deny":[{"prefix":"0.0.0.0/0","expires_unix":4102444800}]}' | write_rules
sleep 3; cat /var/lib/pandora-native/defense/status.json
echo "== table deleted by hand -> restored on next run"
nft delete table inet pandora_defense
systemctl start pandora-native-defense.service
cat /var/lib/pandora-native/defense/status.json; nft list tables | grep pandora
echo "== journal"; journalctl -u pandora-native-defense.service --no-pager -n 6 2>&1 | tail -6
