#!/usr/bin/env bash
# 在 orb 里跑真 App（官方 Linux 包）作教程画面的参照：独立用户、断网、中文界面、2 倍像素，订阅由本机假服务给。
# 坐标与尺寸都是 App 窗口里的逻辑像素，和还原页的 CSS 像素一一对应。
#
# 用法（仓库根，一次只跑一个 App）：
#   ref-app.sh install <App 的 .deb>          装依赖与中文字体，把包里的文件拷进系统（不跑它的安装脚本）
#   ref-app.sh start <程序绝对路径> <窗口名>   起 App，窗口名要和标题完全一致；--fresh 放最前面＝清掉数据，回到第一次打开
#   ref-app.sh size <宽> <高>                 改窗口大小（含 App 自己画的标题栏）
#   ref-app.sh shot <输出.png>                截 App 窗口（连同弹在上面的菜单）
#   ref-app.sh click <x> <y> [1|3]            点一下，3 是右键（桌面版里代替手机的长按）
#   ref-app.sh paste <文字>                   把文字放进剪贴板，在当前输入框里全选再粘贴（x type 打中文会丢字串字）
#   ref-app.sh x <xdotool 参数…>              其余操作，如 x key ctrl+a、x type --delay 5 abc
#   ref-app.sh link <一键导入链接>             等于系统把链接交给 App；订阅地址写 http://127.0.0.1:8088/s/demo
#   ref-app.sh log | stop
set -euo pipefail
BASE=/srv/ref-app
APPUSER=refapp
export DISPLAY=:77
SVC=ref-app

die() { echo "ref-app: $*" >&2; exit 1; }
as() { sudo -u "$APPUSER" env DISPLAY="$DISPLAY" "$@"; }
win() { as xdotool search --onlyvisible --name "^$(cat $BASE/window)\$" 2>/dev/null | tail -1 || true; }
need_win() { W=$(win); [ -n "$W" ] || die "找不到窗口「$(cat $BASE/window)」：看 ref-app.sh log；窗口名用 ref-app.sh x search --name . getwindowname %@ 查"; }
halt() {
  amp orb service stop "$SVC" >/dev/null 2>&1 || true
  # 按用户清，不用 pkill -f：它会匹配到自己这个 shell
  sudo pkill -u "$APPUSER" 2>/dev/null || true
  sleep 1
  sudo rm -f /tmp/.X77-lock /tmp/.X11-unix/X77
}

cmd=${1:-}; shift || true
case "$cmd" in
  install)
    [ -f "${1:-}" ] || die "用法：install <App 的 .deb>"
    sudo apt-get update -qq
    sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq xvfb openbox xdotool xclip dbus-x11 imagemagick fonts-noto-cjk fonts-roboto locales >/dev/null
    sudo DEBIAN_FRONTEND=noninteractive apt-get satisfy -y -qq "$(dpkg-deb -f "$1" Depends)" >/dev/null
    grep -q '^zh_CN.UTF-8' /etc/locale.gen 2>/dev/null || echo 'zh_CN.UTF-8 UTF-8' | sudo tee -a /etc/locale.gen >/dev/null
    sudo locale-gen >/dev/null
    id "$APPUSER" >/dev/null 2>&1 || sudo useradd -m "$APPUSER"
    sudo chmod o-rx "$HOME"   # App 读不到这台 orb 的仓库与凭据
    tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
    dpkg-deb -x "$1" "$tmp"
    for d in usr opt; do [ -d "$tmp/$d" ] && sudo cp -r --no-preserve=ownership "$tmp/$d/." "/$d/"; done
    echo "装好了，程序多半是：$(dpkg-deb -c "$1" | awk '$1 ~ /^-rwx/ {sub(/^\.?\/?/, "/", $6); if ($6 ~ /^\/(usr\/bin|opt)\//) print $6}' | tr '\n' ' ')"
    ;;
  start)
    fresh=; [ "${1:-}" = --fresh ] && { fresh=1; shift; }
    [ -x "${1:-}" ] && [ -n "${2:-}" ] || die "用法：start [--fresh] <程序绝对路径> <窗口名>"
    halt
    [ -z "$fresh" ] || sudo find "/home/$APPUSER" -mindepth 1 -delete
    here=$(cd "$(dirname "$0")" && pwd)
    sudo mkdir -p $BASE
    sudo cp "$here/ref-app.sh" "$here/ref-sub/server.py" "$here/ref-sub/sub.yaml" $BASE/
    echo "$1" | sudo tee $BASE/program >/dev/null
    echo "$2" | sudo tee $BASE/window >/dev/null
    sudo install -d -o "$APPUSER" $BASE/log
    sudo chmod -R a+rX $BASE
    amp orb service start "$SVC" --command "sudo unshare -n bash -c 'ip link set lo up; exec runuser -u $APPUSER -- env -i PATH=/usr/bin:/bin bash $BASE/ref-app.sh _run'" >/dev/null
    for _ in $(seq 40); do sleep 1; W=$(win); [ -n "$W" ] && break; done
    need_win
    as xdotool windowmove "$W" 20 20
    echo "起来了：$(as xdotool getwindowgeometry "$W" | tail -1)（2 倍像素）"
    ;;
  _run)   # 在断网的命名空间里、以 refapp 的身份
    export HOME=/home/$APPUSER LANG=zh_CN.UTF-8 LC_ALL=zh_CN.UTF-8 GDK_BACKEND=x11 GDK_SCALE=2 LIBGL_ALWAYS_SOFTWARE=1 \
      WEBKIT_DISABLE_DMABUF_RENDERER=1 WEBKIT_DISABLE_COMPOSITING_MODE=1 XDG_RUNTIME_DIR=/tmp/ref-app-run
    mkdir -p $XDG_RUNTIME_DIR; chmod 700 $XDG_RUNTIME_DIR
    Xvfb $DISPLAY -screen 0 2000x1900x24 >$BASE/log/xvfb.log 2>&1 &
    sleep 1; openbox >/dev/null 2>&1 &
    python3 -I $BASE/server.py >$BASE/log/sub.log 2>&1 &
    prog=$(cat $BASE/program); cd "$(dirname "$prog")"
    exec dbus-run-session -- "$prog" >$BASE/log/app.log 2>&1
    ;;
  size) need_win; as xdotool windowsize --sync "$W" $(($1 * 2)) $(($2 * 2)); as xdotool windowmove "$W" 20 20 ;;
  shot)
    [ -n "${1:-}" ] || die "用法：shot <输出.png>"
    need_win; eval "$(as xdotool getwindowgeometry --shell "$W")"
    as import -window root png:- | convert png:- -crop "${WIDTH}x${HEIGHT}+${X}+${Y}" +repage "$1"
    ;;
  click) need_win; as xdotool mousemove --window "$W" $(($1 * 2)) $(($2 * 2)) click "${3:-1}" ;;
  paste)
    [ -n "${1:-}" ] || die "用法：paste <文字>"
    # App 粘贴时会先问 TARGETS 再取 UTF8_STRING，xclip 不按次数退出，挂 10 秒后自己停
    printf %s "$1" | as timeout 10 xclip -selection clipboard >/dev/null 2>&1 &
    sleep 0.3; as xdotool key ctrl+a ctrl+v
    ;;
  x) as xdotool "$@" ;;
  link)
    [ -n "${1:-}" ] || die "用法：link <一键导入链接>"
    prog=$(cat $BASE/program)
    # 在真 App 的网络与会话里再起一次并带上链接，系统点链接时就是这样做的
    P=$(pgrep -u "$APPUSER" -f "^$prog" | head -1 || true); [ -n "$P" ] || die "App 没在跑"
    sudo nsenter -t "$P" -n runuser -u "$APPUSER" -- bash -c '
      while IFS= read -r -d "" e; do export "$e"; done <"/proc/$1/environ"
      cd "$(dirname "$2")" && timeout 8 "$2" "$3" >"$4/link.log" 2>&1 || true' _ "$P" "$prog" "$1" $BASE/log
    ;;
  log) tail -n 30 $BASE/log/*.log | iconv -c -t utf-8 ;;
  stop) halt ;;
  *) sed -n '2,16s/^# \{0,1\}//p' "$0"; [ "$cmd" = --help ] || exit 2 ;;
esac
