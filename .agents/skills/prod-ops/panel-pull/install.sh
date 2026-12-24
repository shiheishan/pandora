#!/usr/bin/env bash
# 运维项目用 ssh prod 调用。只安装公钥，不向面板机发仓库写权限。
set -euo pipefail
umask 077
root=/var/lib/pandora-panel-pull
unit=pandora-panel-pull
case ${1:-} in
  install)
    [[ $(uname -m) == x86_64 && ! -e $root/enabled ]]
    for cmd in git curl ssh-keygen flock systemctl; do command -v "$cmd" >/dev/null; done
    read -r type key _ <signing.pub
    [[ $type == ssh-ed25519 && $key =~ ^[a-zA-Z0-9+/=]+$ ]]
    ssh-keygen -lf signing.pub
    install -d -m 0711 "$root"
    install -d -m 0700 "$root/bin" "$root/repo"
    touch "$root/events"
    chmod 0644 "$root/events"
    install -m 700 install.sh "$root/manage.sh"
    printf 'panel %s %s\n' "$type" "$key" >"$root/signers"
    install -m 700 run.sh "$root/run.sh"
    for cmd in ssh scp gh; do install -m 700 local.sh "$root/bin/$cmd"; done
    git -C "$root/repo" init -q
    git -C "$root/repo" config remote.origin.url https://github.com/shiheishan/pandora.git
    git -C "$root/repo" fetch -q --tags origin '+refs/heads/main:refs/remotes/origin/main'
    install -m 644 "$unit.service" "$unit.timer" /etc/systemd/system/
    systemctl daemon-reload ;;
  update)
    # 已装好的机器换成这一份脚本与单元（运维项目经 push.sh 调）。面板机上的副本不随发版更新：12-24 生产的 run.sh
    # 还是 12-19 装的，落后仓库一次修复。先拿 run.sh 的锁：有拉取或升级在跑就等它跑完，等不到什么都不换；
    # 逐个文件原子替换。公钥、仓库、事件、启用状态都不动
    [[ -s $root/signers && -x $root/run.sh && -d $root/repo ]]
    exec 9>"$root/lock"
    flock -w "${PANEL_PULL_UPDATE_WAIT:-600}" 9
    for pair in run.sh:run.sh install.sh:manage.sh local.sh:bin/ssh local.sh:bin/scp local.sh:bin/gh; do
      install -m 700 "${pair%%:*}" "$root/${pair##*:}.new"
      mv -f "$root/${pair##*:}.new" "$root/${pair##*:}"
    done
    for f in "$unit.service" "$unit.timer"; do
      install -m 644 "$f" "/etc/systemd/system/$f.new"
      mv -f "/etc/systemd/system/$f.new" "/etc/systemd/system/$f"
    done
    systemctl daemon-reload
    # 间隔改了要重启定时器才生效；没启用的不动
    if [[ -e $root/enabled ]]; then systemctl restart "$unit.timer"; fi ;;
  enable)
    [[ -s $root/signers && -x $root/run.sh ]]
    touch "$root/enabled"
    systemctl enable --now "$unit.timer" ;;
  disable)
    rm -f "$root/enabled"
    systemctl disable --now "$unit.timer" ;;
  *) exit 64 ;;
esac
