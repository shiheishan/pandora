#!/usr/bin/env bash
# 本机真节点端：把本仓库构建的 pdnd 接到 orb 里的开发面板上，顶替种子里的「开发服务器 1」（种子只做了一次接入、一拍心跳，
# 没有节点端在跑），节点「开发 · 东京 01」（shadowsocks，端口 22101）真的在本机监听、心跳、上报流量。
# ensure-dev-server.sh 每次末尾都会调 start；说明见同目录 SKILL.md「本机节点端」。
#
# 用法（在仓库根）：bash .agents/skills/dev-server/dev-node.sh [start|status|stop|probe]
#   start   构建 pdnd → 没有身份就签安装令牌并 enroll → 起受管服务 pandora-node → 等节点监听、面板看到它在线。可重复跑
#   status  服务是否在跑、端口是否监听、面板上的服务器状态
#   stop    停 pandora-node（身份留着，下次 start 直接用）；要重新接入就删 .amp/in/dev-node/identity
#   probe   像用户一样用一次：取种子用户「开发 · 标准」的订阅（sing-box 格式），用钉住版本的官方 sing-box 经本机节点
#           下载一个 2 MiB 文件、核对内容，再等面板上这一份的已用流量涨上去。全过退出 0
# 令牌只经 0600 文件喂给 enroll，不进命令行、变量与输出。只连开发面板。
set -euo pipefail

die() { echo "dev-node: $*" >&2; exit 1; }
[ -f .agents/skills/dev-server/dev-node.sh ] && [ -f panel/go.mod ] || die "要在仓库根运行"
ports=.amp/dev-ports.json
[ -f "$ports" ] || die "没有 $ports：先跑 bash .agents/skills/dev-server/ensure-dev-server.sh"

action=${1:-start}
root=$(pwd -P)
dir=$root/.amp/in/dev-node
log=$root/.amp/in/dev.log
bin=$root/pdnd/bin/pdnd-dev
api=.agents/skills/dev-server/devapi.sh
grpc=$(jq -r .grpc "$ports")
node_port=22101 # 种子节点的端口（panel/internal/app/dev_seed.go 的 devSeedLine）
server_name='开发服务器 1'
listening() { [ -n "$(ss -ltnH "sport = :$1" 2>/dev/null)" ]; }
body() { bash "$api" "$@" | tail -n +2; }
server_id() { body admin GET /v1/servers | jq -r --arg n "$server_name" '.servers[] | select(.name == $n) | .id' | head -n1; }
server_status() { body admin GET "/v1/servers/$1" | jq -r '(if .heartbeat_online then "在线" else "离线" end) + "（" + .status + "，最后心跳 " + (.last_heartbeat_at // "无") + "，节点端 " + (.agent_version // "无") + "）"'; }

case "$action" in
  status)
    amp orb service status pandora-node >/dev/null 2>&1 && echo "pandora-node：在跑" || echo "pandora-node：没起"
    listening "$node_port" && echo "节点端口 :$node_port 在监听" || echo "节点端口 :$node_port 没在监听"
    id=$(server_id) && [ -n "$id" ] && echo "面板上的「$server_name」：$(server_status "$id")"
    exit 0 ;;
  stop)
    amp orb service stop pandora-node >/dev/null 2>&1 || true
    echo "pandora-node：已停"
    exit 0 ;;
  start | probe) ;;
  *) die "不认识的子命令 $action（start | status | stop | probe）" ;;
esac

if [ "$action" = start ]; then
  listening "$grpc" || die "面板的节点通道 :$grpc 没在监听：重跑 ensure-dev-server.sh（它缺省给 serve 配 PANDORA_GRPC_NODE_PUBLIC_HOST=127.0.0.1）"
  mkdir -p "$dir/state" && chmod 700 "$dir" "$dir/state"
  (cd pdnd && go build -o "$bin" .)
  id=$(server_id)
  [ -n "$id" ] || die "面板上没有「$server_name」：种子没灌（重跑 ensure-dev-server.sh）"

  # 身份按服务器记：开发库重建过（服务器 id 变了）就重新接入
  if [ ! -s "$dir/identity/cert.pem" ] || [ "$(cat "$dir/server_id" 2>/dev/null)" != "$id" ]; then
    amp orb service stop pandora-node >/dev/null 2>&1 || true
    rm -rf "$dir/identity"
    (
      umask 077
      tmp=$(mktemp -d)
      trap 'rm -rf "$tmp"' EXIT
      # 重新接入（join=false）：新身份顶替种子那次接入，种子的私钥本来就没留
      body admin POST "/v1/servers/$id/bootstrap-token" '{}' > "$tmp/boot.json"
      jq -r '.token // empty' "$tmp/boot.json" > "$tmp/token"
      cmd=$(jq -r '.install_command // empty' "$tmp/boot.json")
      rm -f "$tmp/boot.json"
      [ -s "$tmp/token" ] || die "签安装令牌失败（面板没配 PANDORA_GRPC_NODE_PUBLIC_HOST 时会这样）"
      ca=$(sed -nE "s/.*--ca-sha256 '([^']+)'.*/\1/p" <<<"$cmd")
      addr=$(sed -nE "s/.*--panel '([^']+)'.*/\1/p" <<<"$cmd")
      [ -n "$ca" ] && [ -n "$addr" ] || die "安装命令里没有 --panel / --ca-sha256"
      "$bin" enroll --panel "$addr" --ca-sha256 "$ca" --token-stdin --identity-dir "$dir/identity" < "$tmp/token" > "$tmp/enroll.log" 2>&1 ||
        { cat "$tmp/enroll.log" >&2; die "pdnd enroll 失败"; }
      # 配置：状态都在 .amp/in/dev-node；放开私网目标，probe 的下载源在 127.0.0.1
      jq -n --arg addr "$addr" --arg state "$dir/state" --arg ident "$dir/identity" \
        '{log_level: "info", cache_dir: $state, panel: {address: $addr, identity_dir: $ident}, runtime: {allow_private_destinations: true}}' > "$dir/config.json"
    )
    echo "$id" > "$dir/server_id"
    echo "pdnd 已接入「$server_name」"
  fi

  sum=$(sha256sum "$bin" | cut -d' ' -f1)
  if listening "$node_port" && [ "$(cat "$dir/bin.sha" 2>/dev/null)" = "$sum" ]; then
    echo "pandora-node：在跑，复用"
  else
    amp orb service stop pandora-node >/dev/null 2>&1 || true
    amp orb service start pandora-node --cwd "$root" --port "$node_port" \
      --command "'$bin' -c '$dir/config.json' 2>&1 | sed -u -e 's/\\x1b\\[[0-9;]*m//g' -e 's/^/[pandora-node] /' >>'$log'" >/dev/null ||
      { grep -F '[pandora-node]' "$log" | tail -n 20 >&2; die "pandora-node 没起来（日志最后几行在上面）"; }
    echo "$sum" > "$dir/bin.sha"
    echo "pandora-node：已起，节点监听 :$node_port"
  fi
  for _ in $(seq 1 30); do
    st=$(server_status "$id")
    [[ $st == 在线* ]] && break
    sleep 1
  done
  echo "面板上的「$server_name」：$st"
  exit 0
fi

# ---- probe：一个真客户端经本机节点上网，面板记下流量
listening "$node_port" || die "节点没在监听 :$node_port：先跑 bash .agents/skills/dev-server/dev-node.sh start"
work=$(mktemp -d)
pids=()
trap '[ ${#pids[@]} -eq 0 ] || kill "${pids[@]}" 2>/dev/null || true; rm -rf "$work"' EXIT

# sing-box 版本与 SHA-256 只在 node_kick_e2e.sh 里钉一处，这里照它取
sb_version=$(sed -n 's/^SB_VERSION=//p' panel/tests/node_kick_e2e.sh)
sb_sha=$(sed -n 's/^SB_SHA256=//p' panel/tests/node_kick_e2e.sh)
sb_ua=$(sed -n "s/^SUB_UA='\(.*\)'/\1/p" panel/tests/node_kick_e2e.sh)
sb_dir=$root/.amp/in/sing-box-$sb_version
if [ ! -x "$sb_dir/sing-box" ]; then
  asset=sing-box-$sb_version-linux-amd64-glibc.tar.gz
  curl -fsSL -o "$work/$asset" "https://github.com/SagerNet/sing-box/releases/download/v$sb_version/$asset"
  echo "$sb_sha  $work/$asset" | sha256sum -c --quiet - || die "sing-box 下载的 SHA-256 对不上"
  mkdir -p "$sb_dir" && tar -xzf "$work/$asset" -C "$sb_dir" --strip-components=1
fi

sub_id=$(body customer GET /v1/me/subscriptions | jq -r '.subscriptions[] | select(.plan_name == "开发 · 标准") | .id')
[ -n "$sub_id" ] || die "种子用户没有「开发 · 标准」这一份"
used() { body customer GET /v1/me/subscriptions | jq -r --arg id "$sub_id" '.subscriptions[] | select(.id == $id) | .traffic_used'; }
url=$(body customer GET /v1/me/subscription-links | jq -r --arg id "$sub_id" '.links[] | select(.subscription_id == $id) | .url')
curl -fsS -A "$sb_ua" -o "$work/sub.json" "$url" || die "取订阅失败"
# 订阅里的主机名是 example.test，本机解析不了：只把 server 换成 127.0.0.1，其余照订阅
jq --argjson port "$node_port" '{
  log: {level: "warn"},
  inbounds: [{type: "mixed", listen: "127.0.0.1", listen_port: 0}],
  outbounds: [(.outbounds[] | select(.type == "shadowsocks" and .server_port == $port) | .server = "127.0.0.1" | .tag = "proxy")],
  route: {final: "proxy"}
}' "$work/sub.json" > "$work/sb.json"
[ "$(jq '.outbounds | length' "$work/sb.json")" = 1 ] || die "订阅里没有端口 $node_port 的 shadowsocks 节点"
mixed=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')
jq --argjson p "$mixed" '.inbounds[0].listen_port = $p' "$work/sb.json" > "$work/sb2.json"
"$sb_dir/sing-box" run -c "$work/sb2.json" > "$work/sb.log" 2>&1 & pids+=($!)
head -c 2097152 /dev/urandom > "$work/blob"
python3 -u -m http.server 0 --bind 127.0.0.1 --directory "$work" > "$work/http.log" 2>&1 & pids+=($!)
for _ in $(seq 1 50); do
  listening "$mixed" && web=$(sed -nE 's/.*port ([0-9]+).*/\1/p' "$work/http.log" | head -n1) && [ -n "$web" ] && break
  sleep 0.2
done
[ -n "${web:-}" ] || die "本机下载源或 sing-box 没起来：$(cat "$work/sb.log")"

before=$(used)
curl -fsS --socks5-hostname "127.0.0.1:$mixed" -o "$work/got" "http://127.0.0.1:$web/blob" || die "经节点下载失败：$(tail -n5 "$work/sb.log")"
cmp -s "$work/blob" "$work/got" || die "经节点下载的内容和源文件不一样"
echo "[ OK ] 订阅里的节点能用：sing-box $sb_version 经本机 pdnd 下载 2 MiB，内容一致"
# 节点端按周期上报流量，面板入账后这一份的已用流量才变
for i in $(seq 1 60); do
  now=$(used)
  if [ "$now" -gt "$before" ]; then
    echo "[ OK ] 面板记下了流量：「开发 · 标准」已用 $before → $now 字节（${i}s）"
    exit 0
  fi
  sleep 1
done
die "60 秒内面板上的已用流量没变（$before）：看 grep -F '[pandora-node]' $log | tail"
