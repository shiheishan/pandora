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
  enable)
    [[ -s $root/signers && -x $root/run.sh ]]
    touch "$root/enabled"
    systemctl enable --now "$unit.timer" ;;
  disable)
    rm -f "$root/enabled"
    systemctl disable --now "$unit.timer" ;;
  *) exit 64 ;;
esac
