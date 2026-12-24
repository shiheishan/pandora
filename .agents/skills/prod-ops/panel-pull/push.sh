#!/usr/bin/env bash
# 运维项目用：把这个目录里的拉取脚本、包装脚本与定时器换到面板机上（install.sh update），先跑 connect.sh（root）。
# 传上去的只能是已经发版的那一份（12-12 一个停在 dev 的检出把没发版的脚本推上了生产）：origin 必须是本仓库，
# 文件从 origin/main 那个提交的 git 对象里取到私有临时目录再打包，不读工作树（工作树只用来比：和它不一样就拒绝，
# 免得人以为传的是眼前这一份）。索引标记、检查之后才改的文件都影响不到传上去的内容（oracle 审查 12-24）。
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd -P)"
files=(install.sh run.sh local.sh pandora-panel-pull.service pandora-panel-pull.timer)
cd "$here"
url="$(git config --get remote.origin.url)"
[[ $url =~ ^(https://github\.com/|git@github\.com:)shiheishan/pandora(\.git)?$ ]] || { echo "push: origin 不是 shiheishan/pandora，不传" >&2; exit 1; }
git fetch -q origin '+refs/heads/main:refs/remotes/origin/main'
sha="$(git rev-parse --verify 'refs/remotes/origin/main^{commit}')"
prefix="$(git rev-parse --show-prefix)"
stage="$(mktemp -d)"; trap 'rm -rf -- "$stage"' EXIT
for f in "${files[@]}"; do
  # 只认普通文件（不认链接、子模块）
  [[ $(git ls-tree --full-tree "$sha" -- "$prefix$f" | awk '{print $1, $2}') =~ ^100(644|755)\ blob$ ]] || { echo "push: origin/main（${sha:0:9}）上没有普通文件 $prefix$f" >&2; exit 1; }
  git cat-file blob "$sha:$prefix$f" >"$stage/$f"
  cmp -s "$stage/$f" "$f" || { echo "push: $f 和 origin/main（${sha:0:9}）上的不一样，先把检出切到 origin/main 再跑" >&2; exit 1; }
done
# 面板机上：临时目录里解开、换上、打印定时器现在的间隔与状态，临时目录随手删
tar -C "$stage" -cf - "${files[@]}" | ssh prod 'set -euo pipefail; umask 077; d=$(mktemp -d); trap "rm -rf -- \"$d\"" EXIT
  tar -C "$d" --no-same-owner -xf -; cd "$d"; bash install.sh update
  grep -h "^OnUnitInactiveSec=" /etc/systemd/system/pandora-panel-pull.timer
  systemctl show pandora-panel-pull.timer -p ActiveState -p UnitFileState'
echo "push: 面板机已换上 origin/main（${sha:0:9}）的拉取脚本与定时器"
