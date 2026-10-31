#!/bin/bash
# DEF-504 真 systemd 演练（本机 WSL 或任意一次性 Linux 机，root，需要 systemd、nft、Go）：
# 用面板安装器脚本里真实的函数，装内核层防御 → 让助手真的应用一份规则 → 重装（幂等）→ 卸载，最后核对机器回到了装之前的样子。
# 不跑完整的安装流程（那需要面板、令牌与下载）：接入面板、下载、服务启动这几步不在范围内，由面板测试用函数桩覆盖。
# 会建 pandora 用户与组（原本没有时）、/etc/pandora-native、/var/lib/pandora-native*、/usr/local/bin/pandora-native 与几个单元，
# 结束时全部删除；已存在这些路径或用户的机器不要跑（脚本发现就拒绝）。
# 用法：installer-defense-e2e.sh <仓库根目录，Linux 路径>
set -u
REPO="${1:?用法：installer-defense-e2e.sh <仓库根目录>}"
TMPL="$REPO/panel/internal/module/node/service/pdnd_install.sh.tmpl"
UNITS=/etc/systemd/system
fail() { echo "FAIL: $*" >&2; exit 1; }

for p in /etc/pandora-native /var/lib/pandora-native /var/lib/pandora-native-defense /usr/local/bin/pandora-native \
         "$UNITS"/pandora-native.service "$UNITS"/pandora-native-upgrade.path "$UNITS"/pandora-native-defense.path; do
  [ -e "$p" ] && fail "$p 已经存在，这台机器不是一次性的，不跑"
done
created_user=0
if getent passwd pandora >/dev/null 2>&1 || getent group pandora >/dev/null 2>&1; then
  fail "用户或组 pandora 已存在，不跑"
fi

snapshot() {
  { find /etc/systemd/system /etc/pandora-native /var/lib/pandora-native /var/lib/pandora-native-defense /usr/local/bin/pandora-native* \
      /etc/systemd/system/multi-user.target.wants /etc/systemd/system/timers.target.wants -maxdepth 1 2>/dev/null
    getent passwd pandora; getent group pandora
    nft list tables 2>/dev/null | grep pandora_defense
    systemctl list-unit-files 'pandora-native*' --no-legend 2>/dev/null
  } | sort
}

cleanup() {
  systemctl disable --now pandora-native-defense.path pandora-native-defense.timer >/dev/null 2>&1
  systemctl stop pandora-native-defense.service >/dev/null 2>&1
  nft delete table inet pandora_defense >/dev/null 2>&1
  rm -f "$UNITS"/pandora-native.service "$UNITS"/pandora-native-upgrade.path "$UNITS"/pandora-native-upgrade.service \
        "$UNITS"/pandora-native-defense.path "$UNITS"/pandora-native-defense.timer "$UNITS"/pandora-native-defense.service \
        "$UNITS"/pandora-native*.new /usr/local/bin/pandora-native /usr/local/bin/pandora-native.new
  rm -r /etc/pandora-native /var/lib/pandora-native /var/lib/pandora-native-defense 2>/dev/null
  systemctl daemon-reload
  if [ "$created_user" = 1 ]; then userdel pandora 2>/dev/null; groupdel pandora 2>/dev/null; fi
}
trap cleanup EXIT

BEFORE="$(snapshot)"

echo "== 编译节点二进制并载入安装器函数"
(cd "$REPO/pdnd" && go build -o /tmp/pandora-native-e2e .) || fail "编译失败"
export PANDORA_INSTALL_LIB_ONLY=1
# shellcheck disable=SC1090
. "$TMPL"
set +e   # 安装器脚本开了 set -e；这里的断言与清理要自己决定哪一步失败才退出
pandora_ensure_user; created_user=1
install -m 0755 /tmp/pandora-native-e2e "${INSTALL_DIR}/${SERVICE}.new"
rm -f /tmp/pandora-native-e2e
install -d -o pandora -g pandora -m 0750 "$STATE_DIR"   # 对应安装器接入面板那一步建的状态目录
PANEL_ADDR=panel.invalid:9443

# 默认安装：不带 --kernel-defense，什么内核层的东西都不该出现
echo "== 默认安装路径：不留任何内核层防御的痕迹"
KERNEL_DEFENSE=0; DEFENSE_WANTED=0
pandora_defense_wanted
[ "$DEFENSE_WANTED" = 0 ] || fail "缺省不该要内核层防御"
pandora_prepare_files; pandora_commit_files
ls "$UNITS" | grep -q pandora-native-defense && fail "缺省安装不该有内核层防御单元"
[ -e "$DEFENSE_DIR" ] && fail "缺省安装不该建规则目录"
[ -e "$CONFIG_DIR/defense.json" ] && fail "缺省安装不该写 defense.json"
rm -f "$UNITS"/pandora-native.service "$UNITS"/pandora-native-upgrade.path "$UNITS"/pandora-native-upgrade.service \
      "${INSTALL_DIR}/${SERVICE}" "$CONFIG_DIR/config.json"

echo "== 打开内核层防御：装三个单元、建规则目录、打开 kernel_fw"
(cd "$REPO/pdnd" && go build -o "${INSTALL_DIR}/${SERVICE}.new" .) || fail "编译失败"
KERNEL_DEFENSE=1; DEFENSE_WANTED=0
pandora_defense_wanted
[ "$DEFENSE_WANTED" = 1 ] || fail "显式参数应要内核层防御"
pandora_prepare_files; pandora_commit_files
for n in path timer service; do [ -f "$UNITS/pandora-native-defense.$n" ] || fail "缺单元 $n"; done
ls "$UNITS" | grep -q '\.new$' && fail "提交后不该留 .new"
[ "$(stat -c '%U:%G:%a' "$DEFENSE_DIR")" = "pandora:pandora:750" ] || fail "规则目录属主与权限不对：$(stat -c '%U:%G:%a' "$DEFENSE_DIR")"
grep -q '"kernel_fw":{"enabled":true}' "$CONFIG_DIR/defense.json" || fail "defense.json 没打开 kernel_fw：$(cat "$CONFIG_DIR/defense.json")"
systemctl daemon-reload
systemctl enable --now pandora-native-defense.path pandora-native-defense.timer >/dev/null 2>&1 || fail "启用助手单元失败"
systemctl is-active --quiet pandora-native-defense.path || fail "path 单元没在运行"
systemctl is-active --quiet pandora-native-defense.timer || fail "timer 单元没在运行"
systemd-analyze verify "$UNITS"/pandora-native-defense.service "$UNITS"/pandora-native-defense.path "$UNITS"/pandora-native-defense.timer 2>&1 | grep -v "marked executable" | head -5
systemd-analyze security pandora-native-defense.service --no-pager 2>&1 | tail -1

echo "== 节点（pandora 用户）写一份规则，助手真的应用到内核"
RULES="$DEFENSE_DIR/rules.json"
runuser -u pandora -- bash -c "umask 077; cat > '$DEFENSE_DIR/rules.tmp' && mv '$DEFENSE_DIR/rules.tmp' '$RULES'" <<EOF
{"version":1,"seq":1,"enabled":true,"served_ports":[443],"scan":{"enabled":true,"fast_rate":10,"fast_burst":20,"slow_per_min":20,"slow_burst":20,"ttl_sec":600,"drop":false},"never_block":["203.0.113.0/24"],"deny":[{"prefix":"198.51.100.0/24","expires_unix":$(( $(date +%s) + 600 ))}]}
EOF
for i in $(seq 1 40); do [ -s "$DEFENSE_DIR/status.json" ] && break; sleep 0.25; done
grep -q '"ok":true' "$DEFENSE_DIR/status.json" || fail "助手没能应用：$(cat "$DEFENSE_DIR/status.json" 2>&1)"
nft list table inet pandora_defense | grep -q 198.51.100.0/24 || fail "内核里没有 deny 前缀"

echo "== 重装（幂等）：单元刷新、defense.json 不重复、规则与表保持"
before_units="$(cd "$UNITS" && sha256sum pandora-native-defense.*)"
before_json="$(cat "$CONFIG_DIR/defense.json")"
KERNEL_DEFENSE=0; DEFENSE_WANTED=0   # 重装命令不带参数：已经装过，自动继续
pandora_defense_wanted
[ "$DEFENSE_WANTED" = 1 ] || fail "已装过的机器重装应自动继续"
(cd "$REPO/pdnd" && go build -o "${INSTALL_DIR}/${SERVICE}.new" .) || fail "编译失败"
pandora_prepare_files; pandora_commit_files
systemctl daemon-reload
systemctl enable --now pandora-native-defense.path pandora-native-defense.timer >/dev/null 2>&1 || fail "重装后启用失败"
[ "$before_units" = "$(cd "$UNITS" && sha256sum pandora-native-defense.*)" ] || fail "重装后单元内容变了"
[ "$before_json" = "$(cat "$CONFIG_DIR/defense.json")" ] || fail "重装改了 defense.json"
[ "$(grep -o kernel_fw "$CONFIG_DIR/defense.json" | wc -l)" = 1 ] || fail "kernel_fw 重复了"
systemctl is-active --quiet pandora-native-defense.path || fail "重装后 path 单元没在运行"
nft list table inet pandora_defense >/dev/null 2>&1 || fail "重装不该影响内核里已有的表"
KERNEL_DEFENSE=1; DEFENSE_WANTED=0   # 再带参数重装一次：也不重复
install -m 0755 "${INSTALL_DIR}/${SERVICE}" "${INSTALL_DIR}/${SERVICE}.new"
pandora_defense_wanted; pandora_prepare_files; pandora_commit_files || fail "带参数重装的提交失败"
[ "$(grep -o kernel_fw "$CONFIG_DIR/defense.json" | wc -l)" = 1 ] || fail "带参数重装后 kernel_fw 重复了"

echo "== 卸载：停单元、删单元、拆表、清状态目录、关 kernel_fw"
pandora_uninstall_kernel_defense || fail "卸载失败"
ls "$UNITS" | grep -q pandora-native-defense && fail "卸载后还有单元文件：$(ls "$UNITS" | grep pandora-native-defense)"
systemctl list-unit-files 'pandora-native-defense*' --no-legend | grep -q . && fail "systemd 里还认识助手单元"
nft list tables 2>/dev/null | grep -q pandora_defense && fail "卸载后 nft 表还在"
[ -e "$DEFENSE_DIR" ] && fail "规则目录还在"
[ -e "$DEFENSE_STATE" ] && fail "助手状态目录还在"
grep -q '"kernel_fw":{"enabled":false}' "$CONFIG_DIR/defense.json" || fail "kernel_fw 没关：$(cat "$CONFIG_DIR/defense.json")"
[ -x "${INSTALL_DIR}/${SERVICE}" ] || fail "卸载不该动节点二进制"
echo "== 卸载第二次（幂等）"
pandora_uninstall_kernel_defense || fail "第二次卸载失败"

echo "== 清理并核对机器回到装之前的样子"
trap - EXIT
cleanup
AFTER="$(snapshot)"
if [ "$BEFORE" != "$AFTER" ]; then
  diff <(echo "$BEFORE") <(echo "$AFTER") >&2
  fail "清理之后与装之前不一致"
fi
echo "PASS: 安装、重装、卸载都按预期，机器已恢复"
