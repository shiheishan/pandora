#!/usr/bin/env bash
# 装 Playwright 无头 Chromium 要的系统包，尽量不现场走 apt。panel-frontend.yml 与 panel-smoke.yml 在装浏览器之前调用。
#
# 为什么不用 `playwright install --with-deps`：它每次都 apt-get update 拉整套索引再装整张依赖表，
# 镜像慢或抽风时整步超时（12-08，索引 25 kB/s 拉了 3 分 41 秒），或索引没拉全找不到字体包（12-10）。
# runner 镜像里系统库本来就齐，缺的只是一批字体包（几十 MB）。所以：
#   1. 依赖表由 Playwright 自己给：它的 install-deps --dry-run 会调 `apt-get install -s <整张表>`，
#      这里换一个只记参数的假 apt-get 把表截下来，不在仓库里抄一份（升级 Playwright 自动跟着变）。
#   2. 表里的包都装着 → 什么都不做。
#   3. 缺的包在缓存目录里有 .deb（上一次联网时留下，随浏览器一起进 branch-cache）→ dpkg -i 离线装，不碰网络。
#   4. 还缺才联网：只装缺的那几个（不顺带升级已装的库），apt 自带重试与超时，失败再试，
#      第三次加上 Ubuntu 官方源兜底；下载的 .deb 落进缓存目录，写缓存的分支（dev）随这次的缓存存下来。
#      每次尝试限时，到点没装完就掐掉、把镜像表里排第一的镜像摘掉再试。镜像慢但不报错时 apt 不会自己换源，
#      Acquire::http::Timeout 也只管一点数据都收不到：12-24 缓存被配额挤掉那次，Azure 镜像 22 kB/s，21.9 MB 的字体包
#      第一次尝试就耗完了整步的 10 分钟，后面的重试与官方源一次都没轮到。
#      runner 的源是 mirror+file:/etc/apt/apt-mirrors.txt（actions/runner-images 的 configure-apt-sources.sh）：
#      第一行是云厂商的镜像，后面是 Ubuntu 官方源；摘掉第一行，下一次 apt 就从官方源下（12-24 在 ubuntu:24.04 容器里核过）。
#
# 用法（在 panel/frontend 下，node_modules 已装好）：playwright-deps.sh <.deb 缓存目录>
# 走了哪条路写进 $GITHUB_STEP_SUMMARY（没有这个变量时只打到标准输出）。
# 契约用例 playwright-deps_test.sh 用这两个变量换掉限时与镜像表：
#   APT_ATTEMPT_SECONDS  三次尝试各限几秒，缺省 "120 180 180"（调用它的步骤超时是 10 分钟，三次合计要落在里面）
#   APT_MIRRORS          镜像表的路径，缺省 /etc/apt/apt-mirrors.txt
set -euo pipefail
debs="$1"
mkdir -p "$debs"
summary="${GITHUB_STEP_SUMMARY:-/dev/null}"

fake="$(mktemp -d)"
trap 'rm -rf -- "$fake"' EXIT
printf '#!/bin/sh\nprintf "%%s\\n" "$@" > "%s/args"\n' "$fake" > "$fake/apt-get"
chmod +x "$fake/apt-get"
PATH="$fake:$PATH" npx playwright install-deps --dry-run chromium-headless-shell > /dev/null || true
wanted=()
if [ -f "$fake/args" ]; then
  mapfile -t wanted < <(grep -vxE 'install|-.*' "$fake/args")
fi
if [ "${#wanted[@]}" = 0 ]; then
  # Playwright 改了 dry-run 的做法才会到这里：退回它自己的现场安装，提示把这里跟上
  echo "::warning::没截到 Playwright 的依赖表（升级后 install-deps --dry-run 变了？），退回 playwright install-deps 现场装"
  npx playwright install-deps chromium-headless-shell
  exit 0
fi

installed() { dpkg-query -W -f='${Status}' "$1" 2>/dev/null | grep -qx 'install ok installed'; }
missing() {
  local p
  for p in "${wanted[@]}"; do installed "$p" || echo "$p"; done
}
report() { echo "$1"; echo "Playwright 系统依赖：$1" >> "$summary"; }

need="$(missing)"
if [ -z "$need" ]; then
  report "表里 ${#wanted[@]} 个包都已装好，没走 apt"
  exit 0
fi
echo "缺：$(echo $need)"

if compgen -G "$debs/*.deb" > /dev/null; then
  # 只装没装的：缓存里的 .deb 可能比镜像里已有的旧，不拿它降级
  todo=()
  for d in "$debs"/*.deb; do
    installed "$(dpkg-deb -f "$d" Package)" || todo+=("$d")
  done
  if [ "${#todo[@]}" -gt 0 ]; then
    sudo DEBIAN_FRONTEND=noninteractive dpkg -i "${todo[@]}" || echo "dpkg -i 没装全，下面看还缺什么"
  fi
  need="$(missing)"
  if [ -z "$need" ]; then
    report "缓存命中，dpkg -i 离线装了 ${#todo[@]} 个 .deb，没走 apt"
    exit 0
  fi
  # 镜像变了、缓存里的那份不够用：照样联网补上，但这份缓存键已命中、不会重写，要留意
  echo "::warning::缓存里的 .deb 不够用（还缺：$(echo $need)），联网补装"
fi

opts=(-o Acquire::Retries=5 -o Acquire::http::Timeout=30 -o Acquire::https::Timeout=30
  -o Acquire::Languages=none -o "Dir::Cache::Archives=$debs")
mkdir -p "$debs/partial"
read -r -a limits <<<"${APT_ATTEMPT_SECONDS:-120 180 180}"
mirrors="${APT_MIRRORS:-/etc/apt/apt-mirrors.txt}"
# 一次尝试：update 加 install 合起来限时 $1 秒。到点先 TERM，10 秒后还在就 KILL；超时的退出码是 124 或 137。
# 下了一半的 .deb 留在 partial 里，下一次接着下
apt_try() {
  local limit="$1" start=$SECONDS left
  sudo timeout -k 10 "$limit" apt-get "${opts[@]}" -q update || return
  left=$((limit - (SECONDS - start)))
  if [ "$left" -le 0 ]; then return 124; fi
  # shellcheck disable=SC2086 # need 是空白分隔的包名
  sudo DEBIAN_FRONTEND=noninteractive timeout -k 10 "$left" \
    apt-get "${opts[@]}" -q -y --no-install-recommends --fix-broken install $need
}
for attempt in 1 2 3; do
  . /etc/os-release
  if [ "$attempt" = 3 ] && [ "$ID" = ubuntu ]; then
    # 前两次都失败多半是 runner 配的镜像出了问题：加上官方源再试
    sudo tee /etc/apt/sources.list.d/zz-ci-fallback.sources > /dev/null <<EOF
Types: deb
URIs: http://archive.ubuntu.com/ubuntu
Suites: ${VERSION_CODENAME} ${VERSION_CODENAME}-updates
Components: main universe
Signed-By: /usr/share/keyrings/ubuntu-archive-keyring.gpg

Types: deb
URIs: http://security.ubuntu.com/ubuntu
Suites: ${VERSION_CODENAME}-security
Components: main universe
Signed-By: /usr/share/keyrings/ubuntu-archive-keyring.gpg
EOF
  fi
  rc=0
  apt_try "${limits[attempt - 1]}" || rc=$?
  if [ "$rc" = 0 ]; then break; fi
  if [ "$attempt" = 3 ]; then
    echo "::error::apt 三次都没装上：$(echo $need)"
    exit 1
  fi
  if [ "$rc" = 124 ] || [ "$rc" = 137 ]; then
    # 慢不是抽风，等一会儿再试同一个镜像没有用：马上换源重试，不睡
    echo "第 $attempt 次 apt ${limits[attempt - 1]} 秒没装完（镜像太慢）"
    if [ "$attempt" = 1 ] && [ -f "$mirrors" ] && [ "$(grep -c . "$mirrors")" -gt 1 ]; then
      echo "::warning::apt 镜像 $(head -n 1 "$mirrors" | cut -f1) 太慢，摘掉它，改走 $(sed -n 2p "$mirrors" | cut -f1)"
      sudo sed -i 1d "$mirrors"
    fi
  else
    echo "第 $attempt 次 apt 失败，$((attempt * 15)) 秒后重试"
    sleep $((attempt * 15))
  fi
done
sudo chown -R "$(id -u):$(id -g)" "$debs"
rm -rf -- "$debs/partial" "$debs/lock"

need="$(missing)"
if [ -n "$need" ]; then
  echo "::error::apt 装完仍缺：$(echo $need)"
  exit 1
fi
report "缓存里没有可用的 .deb，联网用 apt 装了（第 $attempt 次成功），$(ls "$debs" | grep -c '\.deb$') 个 .deb 已留进缓存目录"
