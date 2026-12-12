#!/usr/bin/env bash
# 仅给面板机本地的 plan/apply 用，沿用原脚本的 prod 传输约定。没有 SSH 密钥或 GitHub 令牌。
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
case ${0##*/} in
  ssh)
    if [[ $1 == -n ]]; then shift; exec </dev/null; fi
    [[ $1 == prod ]]; shift
    exec bash -c "$*" ;;
  scp)
    [[ $1 == -q && ${!#} =~ ^prod:/var/lib/pandora-upgrade/tool/\.push\.[a-zA-Z0-9]+/$ ]]
    dest=${!#}; exec cp -- "${@:2:$#-2}" "${dest#prod:}" ;;
  gh)
    case "$1 $2" in
      'repo view') echo shiheishan/pandora ;;
      'release download')
        v=$3; shift 3
        if [[ $1 == -R ]]; then shift 2; fi
        [[ $1 == -p && $v =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ && $2 =~ ^[a-zA-Z0-9._-]+$ ]]
        out=-; if [[ $3 == -D ]]; then out=$4/$2; else [[ $3 == -O && $4 == - ]]; fi
        exec curl --proto '=https' --max-time 180 -fsSL -o "$out" "https://github.com/shiheishan/pandora/releases/download/$v/$2" ;;
      'release view')
        [[ $3 =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
        curl --proto '=https' --max-time 15 -fsSL "https://api.github.com/repos/shiheishan/pandora/releases/tags/$3" | jq -er 'select(.draft == false) | 1' ;;
      *) exit 64 ;;
    esac ;;
  *) exit 64 ;;
esac
