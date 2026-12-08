#!/usr/bin/env bash
# 发版出事时的自动发现与自动回滚（调研原型，不进 CI 清单）：借 upgrade_mock_test.sh 的桩（假 systemctl、curl、pandora、
# 假库），每个场景断言「修好以后应有的样子」。对着 dev 上现在的 upgrade.sh 跑会红，对着原型跑是绿的：
#   UPGRADE_SH=<某一版 upgrade.sh> bash upgrade_safety_mock_test.sh      # 缺省用同目录的 upgrade.sh
# 场景：
#   A install 装上的新版起来以后 readyz 503：应自动回到上一版（现在：报「install 完成」，坏着）
#   B install 中途迁移失败（真 install.sh 先停服再迁移）：应退掉已跑的迁移、回到上一版、服务在跑（现在：停着服退出）
#   C install 回滚要退的迁移被 Down 守卫拦住（同 00220 有退款先到的挂账案）：不能留着停服，应把服务起回来、退出码 3
#   D upgrade 观察窗口（3 分钟）之后才开始崩溃重启，这一版验证过只换程序：守护期里应自动回滚（现在：报成功，一直崩）
#   E 同 D，但这一版回滚要退迁移：不自动退迁移（会丢数据），退出码 3 交运维（现在：报成功）
#   F 同 D，这一版没有迁移：守护期里自动回滚
#   G upgrade 的自动回滚要退的迁移被 Down 守卫拦住：不能留着停服，应把服务起回来、退出码 3（现在：停着服退出）
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd -P)"
HARNESS="$(mktemp)"
# 桩：upgrade_mock_test.sh 第一个用例之前的部分
awk '/^# 1\. 正常升级/ { exit } { print }' "$HERE/upgrade_mock_test.sh" >"$HARNESS"
# shellcheck disable=SC1090
source "$HARNESS"
rm -f -- "$HARNESS"
UP="${UPGRADE_SH:-$HERE/upgrade.sh}"
results=()
check() { # <场景> <条件描述> <命令…>
  local name="$1" what="$2"; shift 2
  if "$@"; then results+=("PASS $name：$what"); else results+=("FAIL $name：$what"); FAILED=1; fi
}
FAILED=0
state() { printf 'rc=%s 程序迁移号=%s 库=%s 服务=%s' "$1" "$(bin_max)" "$(db_top)" "$([ -f "$T/running" ] && echo 在跑 || echo 停着)"; }

# 假 systemctl 加一个标记：LATECRASH=n 的程序在 NRestarts 被查到第 n 次之后开始每次查都多一次重启（观察窗口之后才崩）
cat >"$T/bin/systemctl" <<EOF
#!/usr/bin/env bash
printf '%s\n' "\$*" >>"$T/ops.log"
case "\$1" in
  start)
    if [ "\$2" = pandora-backup.service ]; then [ ! -f "$T/backup_fail" ] && echo backup >>"$T/order.log" && exit 0; exit 1; fi
    echo start >>"$T/order.log"; touch "$T/running"; rm -f "$T/nq" ;;
  stop) echo stop >>"$T/order.log"; rm -f "$T/running" ;;
  is-active) [ -f "$T/running" ] ;;
  show)
    case "\$*" in
      *Result*) [ -f "$T/backup_fail" ] && echo failed || echo success ;;
      *NRestarts*)
        bin="$T/sb/opt/pandora/bin/pandora"
        late=\$(sed -n 's/.*LATECRASH=\([0-9]*\).*/\1/p' "\$bin" | head -n 1)
        q=\$(( \$(cat "$T/nq" 2>/dev/null || echo 0) + 1 )); echo "\$q" >"$T/nq"
        if [ -f "$T/running" ] && { grep -q CRASHLOOP "\$bin" || { [ -n "\$late" ] && [ "\$q" -gt "\$late" ]; }; }; then
          n=\$(cat "$T/restarts" 2>/dev/null || echo 0); echo \$((n + 1)) >"$T/restarts"; echo \$((n + 1))
        else cat "$T/restarts" 2>/dev/null || echo 0; fi ;;
    esac ;;
esac
EOF
chmod 0755 "$T/bin/systemctl"

# 真 install.sh 在 [4/8] 先停服，迁移失败时不起服务（install.sh 第 188 行）：假 install.sh 照此补一行先停服
realistic_install() {
  local d
  for d in "$@"; do
    sed -i '3a rm -f "'"$T"'/running"; echo stop >>"'"$T"'/order.log"' "$d/deploy/install.sh"
    (cd "$d" && find bin deploy geoip pdnd-dist -type f -print0 | sort -z | xargs -0 sha256sum >SHA256SUMS)
  done
}
reset_install() { # 现在装着 v1（迁移 3），安装记录是同一份 install.sh 写的
  reset; rm -f "$T/nq"
  realistic_install "$T/v1"
  cp "$T/v1/SHA256SUMS" "$SB/opt/pandora/install.sha256"
}
install_to() { local tree="$1"; shift; run PANDORA_UPGRADE_TREE="$tree" PANDORA_UPGRADE_PREV_TREE="$T/v1" PANDORA_UPGRADE_GUARD_SECONDS=4 "$@" bash "$UP" install; }

# A
reset_install
make_tree "$T/v3" v3.0.0 5 UNIT2 BROKEN; realistic_install "$T/v3"
rc=0; install_to "$T/v3" || rc=$?
echo "A 现在：$(state "$rc")；$(grep -o 'install 完成[^。]*' "$T/out" | head -n 1)"
check A '新版装完不健康，自动回到 v1（迁移 3，服务在跑，退出码 2）' \
  test "$rc/$(bin_max)/$(db_top)/$([ -f "$T/running" ] && echo up)" = 2/3/3/up

# B
reset_install
make_tree "$T/v3" v3.0.0 5 UNIT2 FAILAT=5; realistic_install "$T/v3"
rc=0; install_to "$T/v3" || rc=$?
echo "B 现在：$(state "$rc")"
check B 'install 中途迁移失败，退掉已跑的 4、回到 v1、服务在跑（退出码 2）' \
  test "$rc/$(bin_max)/$(db_top)/$([ -f "$T/running" ] && echo up)" = 2/3/3/up

# C
reset_install
make_tree "$T/v3" v3.0.0 5 UNIT2 BROKEN DOWNGUARD=5; realistic_install "$T/v3"
touch "$T/guard"
rc=0; install_to "$T/v3" || rc=$?
echo "C 现在：$(state "$rc")"
check C '回滚退不动迁移时不留着停服：服务在跑、退出码 3' \
  test "$rc/$([ -f "$T/running" ] && echo up)" = 3/up

upgrade_guard() { local tree="$1"; shift; run PANDORA_UPGRADE_TREE="$tree" PANDORA_UPGRADE_GUARD_SECONDS=6 "$@" bash "$UP" upgrade; }
# D：观察窗口 2 次检查（两个服务，第 1–6 次查 NRestarts），之后才崩
reset; rm -f "$T/nq"
make_tree "$T/v2" v2.0.0 5 SWAPFROM=v1.0.0 LATECRASH=6
rc=0; upgrade_guard "$T/v2" || rc=$?
echo "D 现在：$(state "$rc")；重启次数 $(cat "$T/restarts" 2>/dev/null || echo 0)"
check D '窗口之后才崩、验证过只换程序：守护期里自动回滚，只换程序（程序 3、库留在 5、退出码 2）' \
  test "$rc/$(bin_max)/$(db_top)/$([ -f "$T/running" ] && echo up)" = 2/3/5/up

# E
reset; rm -f "$T/nq"
make_tree "$T/v2" v2.0.0 5 LATECRASH=6
rc=0; upgrade_guard "$T/v2" || rc=$?
echo "E 现在：$(state "$rc")"
check E '窗口之后才崩、回滚要退迁移：不自动退（库留在 5），退出码 3 交运维' \
  test "$rc/$(db_top)" = 3/5

# F
reset; rm -f "$T/nq"
make_tree "$T/v2" v2.0.0 3 LATECRASH=6
rc=0; upgrade_guard "$T/v2" || rc=$?
echo "F 现在：$(state "$rc")"
check F '窗口之后才崩、没有迁移：守护期里自动回滚（退出码 2）' \
  test "$rc/$([ -f "$T/running" ] && echo up)" = 2/up

# G：upgrade 观察窗口里不健康，这一版没验证过只换程序，自动回滚要退的迁移被 Down 守卫拦住
reset; rm -f "$T/nq"
make_tree "$T/v2" v2.0.0 5 BROKEN DOWNGUARD=5
touch "$T/guard"
rc=0; run PANDORA_UPGRADE_TREE="$T/v2" bash "$UP" upgrade || rc=$?
echo "G 现在：$(state "$rc")"
check G '自动回滚退不动迁移时不留着停服：服务在跑、退出码 3' \
  test "$rc/$([ -f "$T/running" ] && echo up)" = 3/up

printf '%s\n' "${results[@]}"
exit "$FAILED"
