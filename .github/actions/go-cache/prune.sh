#!/usr/bin/env bash
# Go 构建缓存「只留这次用到的」：go-cache 恢复后调 mark，go-cache/save 存之前调 prune。
# 不裁的话按前缀恢复、再整份存回去，缓存只增不减（Go 自己只清 5 天没用过的条目）：
# 12-24 量的，panel-build 压缩后 1459 MB，光下载解压就 45 秒上下，而只编一遍 pandora、nodesim、pandora-native 的缓存压缩后 257 MB。
#
# 怎么认「用到」：Go 每用一次缓存条目就把它的 mtime 改成现在，但 mtime 不到 1 小时的不改（cmd/go/internal/cache 的 mtimeInterval）。
# mark 把恢复出来的条目统一改成 2 小时前，并在缓存目录外放一个 1 小时前的标记文件；之后用到的条目 mtime 变成现在，
# 新写的本来就是现在。prune 删掉不比标记新的条目，也就是恢复出来、这次却没用到的那些。
# 条目是 <两位十六进制>/ 下以 -a（动作）、-d（产物，文件或目录）结尾的那一层；trim.txt、README 不动。
# 裁多了只会让下一次多编几个包，不影响结果。
#
# prune 还算出留下的内容里这次新写的占百分之几（mark 时记下了恢复出来的条目名），写进 <标记文件>.new-percent：
# go-cache/save 拿它决定这次值不值得重存。什么都没恢复出来时是 100。
# 还算出恢复出来的内容这次裁掉了百分之几，写进 <标记文件>.pruned-percent，是重存的另一个理由：只看新写占比时，
# 虚胖的旧缓存永远等不到重存。12-24 dev 上看到的：pdnd-cross 恢复出 3182 MB、裁完 1354 MB、新写 0%，没存，下次还是下载那份大的。
# 什么都没恢复出来时是 0。
# 契约用例：.github/scripts/go-cache_test.sh。
#
# zips 管的是模块缓存（GOMODCACHE）：删掉 cache/download 下各模块的 .zip，go-cache 在存模块缓存之前调。
# Go 编译只读解开的 <模块>@<版本>/ 目录，凭同目录的 .ziphash 对 go.sum，zip 只在 go mod download、go mod verify 时才要；
# 留下 .mod、.info、.ziphash。量出来的数字在 go-cache 的说明里。
#
# 用法：prune.sh mark  <GOCACHE> <标记文件>
#       prune.sh prune <GOCACHE> <标记文件>
#       prune.sh zips  <GOMODCACHE>
set -euo pipefail
usage() { echo "用法: $0 <mark|prune> <GOCACHE> <标记文件> | zips <GOMODCACHE>" >&2; exit 2; }
if [ "${1:-}" = zips ]; then
  [ "$#" -eq 2 ] || usage
  [ -d "$2/cache/download" ] || { echo "go-cache：$2 下没有 cache/download，没有 zip 可删"; exit 0; }
  before=$(du -sm "$2" | cut -f1)
  find "$2/cache/download" -type f -name '*.zip' -delete
  echo "go-cache：模块缓存删掉 zip，${before} MB → $(du -sm "$2" | cut -f1) MB"
  exit 0
fi
[ "$#" -eq 3 ] || usage
mode="$1" dir="$2" marker="$3"

entries() { find "$dir" -mindepth 2 -maxdepth 2 -name '*-[ad]' "$@"; }
# 标准输入里每行一个条目路径，合计 KB（空输入是 0）
total_kb() { xargs -r -d '\n' du -sk | awk '{ s += $1 } END { print s + 0 }'; }

case "$mode" in
  mark)
    mkdir -p "$dir" "$(dirname "$marker")"
    entries -exec touch -c -d '2 hours ago' {} +
    touch -d '1 hour ago' "$marker"
    entries | sort > "$marker.restored"
    echo "go-cache：恢复出 $(wc -l < "$marker.restored") 个条目，$(du -sm "$dir" | cut -f1) MB"
    ;;
  prune)
    [ -f "$marker" ] && [ -f "$marker.restored" ] || { echo "没有标记文件 $marker：先 mark 再 prune" >&2; exit 2; }
    before=$(du -sm "$dir" | cut -f1)
    # 不比标记新的都是恢复出来、这次没用到的：先量大小再删
    pruned_kb=$(entries ! -newer "$marker" | total_kb)
    entries ! -newer "$marker" -exec rm -rf {} +
    entries | sort > "$marker.kept"
    kept_kb=$(total_kb < "$marker.kept")
    new_kb=$(comm -23 "$marker.kept" "$marker.restored" | total_kb)
    percent=100
    if (( kept_kb > 0 )); then percent=$(( new_kb * 100 / kept_kb )); fi
    echo "$percent" > "$marker.new-percent"
    # 恢复出来的 = 裁掉的 + 留下的里不是新写的
    restored_kb=$(( pruned_kb + kept_kb - new_kb ))
    pruned=0
    if (( restored_kb > 0 )); then pruned=$(( pruned_kb * 100 / restored_kb )); fi
    echo "$pruned" > "$marker.pruned-percent"
    echo "go-cache：裁掉这次没用到的条目，${before} MB → $(du -sm "$dir" | cut -f1) MB（恢复出来的裁掉 ${pruned}%），留下 $(wc -l < "$marker.kept") 个条目，其中这次新写的占 ${percent}%"
    ;;
  *) usage ;;
esac
