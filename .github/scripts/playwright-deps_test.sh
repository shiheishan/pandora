#!/usr/bin/env bash
# playwright-deps.sh 联网那条路的契约用例：npx、dpkg-query、sudo、apt-get 都换成假的，不碰网络也不要 root。
#   1. 镜像慢（假 apt-get 的 install 一直不结束）：第一次尝试到限时被掐掉，镜像表里排第一的镜像被摘掉，
#      第二次从剩下的源装上，脚本成功；整个过程不等第一次自己跑完，也不在两次之间睡。
#   2. 镜像正常：第一次就装上，镜像表原样不动。
# 守的是 12-24 那次：缓存落空后镜像 22 kB/s，第一次尝试耗完了整步的 10 分钟，重试与官方源一次都没轮到。
# panel-frontend.yml 的 frontend-checks 在装系统包之前跑它。
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd -P)"
T="$(mktemp -d)"
trap 'rm -rf -- "$T"' EXIT
fail() { echo "playwright-deps test: FAIL：$*" >&2; exit 1; }

mkdir -p "$T/bin"
# 假 npx：Playwright 的 install-deps --dry-run 会调 apt-get install <整张表>，这里照样调一次（被脚本自己的假 apt-get 截走）
printf '#!/bin/sh\nexec apt-get install -y --no-install-recommends pkg-a pkg-b\n' > "$T/bin/npx"
# 假 dpkg-query：状态目录里有同名文件就算装了
printf '#!/bin/sh\nfor a in "$@"; do last="$a"; done\n[ -e "$STATE/installed/$last" ] && printf "install ok installed"\n' > "$T/bin/dpkg-query"
# 假 sudo：前面的 VAR=值 导出后照原样执行
printf '#!/bin/sh\nwhile case "$1" in *=*) true ;; *) false ;; esac; do export "$1"; shift; done\nexec "$@"\n' > "$T/bin/sudo"
# 假 apt-get：update 立刻成功；install 在镜像表第一行还是慢镜像时一直睡，否则把包「装上」并留下 .deb
cat > "$T/bin/apt-get" <<'EOF'
#!/bin/sh
echo "$*" >> "$STATE/apt.log"
case " $* " in *" update "*) exit 0 ;; esac
if head -n 1 "$APT_MIRRORS" | grep -q slow; then exec sleep 60; fi
for p in pkg-a pkg-b; do touch "$STATE/installed/$p" "$DEBS/$p.deb"; done
EOF
chmod +x "$T/bin/"*

# 跑一次脚本：$1 是镜像表第一行的主机名；输出留在 $T/out，退出码留在 $T/rc，用时（秒）留在 $T/took
run() {
  rm -rf "$T/state" "$T/debs"
  mkdir -p "$T/state/installed" "$T/debs"
  printf 'http://%s/ubuntu/\tpriority:1\nhttp://official.test/ubuntu/\tpriority:2\n' "$1" > "$T/mirrors"
  local start=$SECONDS rc=0
  PATH="$T/bin:$PATH" STATE="$T/state" DEBS="$T/debs" APT_MIRRORS="$T/mirrors" APT_ATTEMPT_SECONDS="2 20 20" \
    GITHUB_STEP_SUMMARY=/dev/null bash "$HERE/playwright-deps.sh" "$T/debs" > "$T/out" 2>&1 || rc=$?
  echo "$rc" > "$T/rc"
  echo $((SECONDS - start)) > "$T/took"
}

run slow.test
[ "$(cat "$T/rc")" = 0 ] || { cat "$T/out" >&2; fail "镜像慢时脚本没成功（退出码 $(cat "$T/rc")）：限时没掐掉第一次，或换源后没装上"; }
# 第一次限时 2 秒，假的慢镜像要睡 60 秒，两次失败之间原来还要睡 15 秒：10 秒以内说明是掐掉后马上换源重试的
(( $(cat "$T/took") < 10 )) || fail "镜像慢时用了 $(cat "$T/took") 秒：第一次没到限时就掐，或掐掉后还在睡"
[ "$(wc -l < "$T/mirrors")" = 1 ] && grep -q official.test "$T/mirrors" || fail "慢的镜像没从镜像表里摘掉：$(tr '\n' ' ' < "$T/mirrors")"
grep -q '第 2 次成功' "$T/out" || { cat "$T/out" >&2; fail "应当第 2 次成功"; }
[ "$(grep -c ' install ' "$T/state/apt.log")" = 2 ] || fail "install 应当正好试两次，实际 $(grep -c ' install ' "$T/state/apt.log") 次"

run fast.test
[ "$(cat "$T/rc")" = 0 ] || { cat "$T/out" >&2; fail "镜像正常时脚本没成功（退出码 $(cat "$T/rc")）"; }
grep -q '第 1 次成功' "$T/out" || { cat "$T/out" >&2; fail "镜像正常时应当第 1 次成功"; }
[ "$(wc -l < "$T/mirrors")" = 2 ] || fail "镜像正常时不该动镜像表"
echo "playwright-deps test: ok"
