#!/usr/bin/env bash
# go-cache 裁剪（.github/actions/go-cache/prune.sh）的契约用例，用真的 go 编一个小模块来核：
#   1. mark 之后恢复出来的条目都不比标记新；
#   2. 之后用到的条目（这次编的 ./a 连同它依赖的标准库）prune 留下：裁完再编 ./a 一次编译器都不调（go build -x 的输出里没有 compile）；
#   3. 没用到的条目（只有 ./b 用的）prune 删掉：裁完条目变少，再编 ./b 要重新调编译器；
#   4. 「这次新写的占百分之几」（go-cache/save 拿它决定存不存）：什么都没重编时是 0，改了源码重编过大于 0，什么都没恢复出来时是 100。
#   5. 「恢复出来的内容裁掉了百分之几」（go-cache/save 的另一个存的理由：旧缓存虚胖时重存一份瘦的）：裁掉了 ./b 独用的条目时大于 0，
#      恢复出来的全用上了是 0，什么都没恢复出来时也是 0。
#   6. 模块缓存删掉 zip（prune.sh zips，go-cache 存模块缓存之前调）以后断网照样能编：Go 只认解开的目录与 .ziphash。
#      哪天 Go 改成要 zip，CI 不会红，只会每次悄悄把 zip 重新下一遍。
# 它守的是 Go「用到缓存条目就刷新 mtime、不到 1 小时的不刷」这条行为：哪天 Go 改了，prune 会把用到的条目也删掉，
# 缓存悄悄失效、CI 只是变慢不会红，所以由这里在升 Go 时报出来。panel-newstack.yml 的 lint job 跑它（已装好 go.mod 那一版 Go）。
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd -P)"
PRUNE="$HERE/../actions/go-cache/prune.sh"
T="$(mktemp -d)"
# 模块缓存里解开的源码是只读的，先放开再删
trap 'chmod -R u+w "$T" 2>/dev/null; rm -rf -- "$T"' EXIT
fail() { echo "go-cache test: FAIL：$*" >&2; exit 1; }

export GOCACHE="$T/cache" GOFLAGS=-mod=mod GOWORK=off GOTOOLCHAIN=local
mkdir -p "$T/m/a" "$T/m/b" "$T/m/lib" "$T/m/only"
cd "$T/m"
printf 'module m\n\ngo 1.21\n' > go.mod
printf 'package lib\n\nfunc Name() string { return "lib" }\n' > lib/lib.go
printf 'package only\n\nfunc Name() string { return "only-b" }\n' > only/only.go
printf 'package main\n\nimport "m/lib"\n\nfunc main() { println(lib.Name()) }\n' > a/main.go
printf 'package main\n\nimport "m/only"\n\nfunc main() { println(only.Name()) }\n' > b/main.go

entries() { find "$GOCACHE" -mindepth 2 -maxdepth 2 -name '*-[ad]' "$@" | wc -l; }
build() { rm -f "$T/$1.bin"; go build -o "$T/$1.bin" "./$1"; }
# 再编一次，数调了几次编译器：-x 只打印真执行的命令，命中缓存的包不出现
compiles() { rm -f "$T/$1.bin"; go build -x -o "$T/$1.bin" "./$1" 2>&1 | grep -c '/compile ' || true; }

build a
build b
bash "$PRUNE" mark "$GOCACHE" "$T/marker" > /dev/null
all=$(entries)
(( all > 0 )) || fail "编完两个程序缓存里没有条目"
(( $(entries -newer "$T/marker") == 0 )) || fail "mark 之后还有比标记新的条目"

build a
bash "$PRUNE" prune "$GOCACHE" "$T/marker" > /dev/null
kept=$(entries)
(( $(cat "$T/marker.new-percent") == 0 )) || fail "什么都没重编，新写的占比却是 $(cat "$T/marker.new-percent")%"
(( kept > 0 )) || fail "prune 把用到的条目也删光了"
(( kept < all )) || fail "prune 没删掉没用到的条目（${all} → ${kept}）"
(( $(cat "$T/marker.pruned-percent") > 0 )) || fail "裁掉了只有 ./b 用的条目，裁掉的占比却是 $(cat "$T/marker.pruned-percent")%"

n=$(compiles a)
(( n == 0 )) || fail "裁完再编 ./a 调了 ${n} 次编译器：用到的条目被 prune 删了（Go 刷新 mtime 的行为变了？）"
n=$(compiles b)
(( n > 0 )) || fail "裁完再编 ./b 没调编译器：只有 ./b 用的条目没被 prune 删掉，或者上一条断言认不出重编"

# 改了源码再编：新写的占比大于 0
bash "$PRUNE" mark "$GOCACHE" "$T/marker" > /dev/null
# 占比按字节算、取整：让 lib 带上 4 MB 的字符串，重编出来的产物才占得到百分之一以上
{ printf 'package lib\n\nfunc Name() string { return blob[:3] }\n\nconst blob = "'; head -c 4194304 /dev/zero | tr '\0' x; printf '"\n'; } > lib/lib.go
build a
bash "$PRUNE" prune "$GOCACHE" "$T/marker" > /dev/null
(( $(cat "$T/marker.new-percent") > 0 )) || fail "改了 lib 重编过，新写的占比却是 0"

# 恢复出来的条目全用上了：裁掉的占比是 0（上面改 lib 那轮裁掉过旧的 lib 产物，这里原样再编一遍）
bash "$PRUNE" mark "$GOCACHE" "$T/marker" > /dev/null
build a
bash "$PRUNE" prune "$GOCACHE" "$T/marker" > /dev/null
(( $(cat "$T/marker.pruned-percent") == 0 )) || fail "恢复出来的条目全用上了，裁掉的占比却是 $(cat "$T/marker.pruned-percent")%"

# 什么都没恢复出来（冷缓存）：全是新写的
export GOCACHE="$T/cold"
bash "$PRUNE" mark "$GOCACHE" "$T/marker-cold" > /dev/null
build a
bash "$PRUNE" prune "$GOCACHE" "$T/marker-cold" > /dev/null
(( $(cat "$T/marker-cold.new-percent") == 100 )) || fail "冷缓存编完，新写的占比应当是 100，实际 $(cat "$T/marker-cold.new-percent")"
(( $(cat "$T/marker-cold.pruned-percent") == 0 )) || fail "冷缓存没东西可裁，裁掉的占比应当是 0，实际 $(cat "$T/marker-cold.pruned-percent")"

# 模块缓存删掉 zip 以后断网照样能编。依赖从本地目录搭的代理下，不碰网络
mkdir -p "$T/proxy/dep.test/d/@v" "$T/z/dep.test/d@v1.0.0" "$T/use"
printf 'module dep.test/d\n\ngo 1.21\n' > "$T/z/dep.test/d@v1.0.0/go.mod"
printf 'package d\n\nfunc Name() string { return "d" }\n' > "$T/z/dep.test/d@v1.0.0/d.go"
# 模块 zip 里的路径要带 <模块>@<版本>/ 前缀、不能有目录项
(cd "$T/z" && python3 -c 'import sys, zipfile
with zipfile.ZipFile(sys.argv[1], "w") as z:
    for f in sys.argv[2:]: z.write(f)' "$T/proxy/dep.test/d/@v/v1.0.0.zip" dep.test/d@v1.0.0/go.mod dep.test/d@v1.0.0/d.go)
cp "$T/z/dep.test/d@v1.0.0/go.mod" "$T/proxy/dep.test/d/@v/v1.0.0.mod"
echo '{"Version":"v1.0.0"}' > "$T/proxy/dep.test/d/@v/v1.0.0.info"
echo v1.0.0 > "$T/proxy/dep.test/d/@v/list"
cd "$T/use"
printf 'module use\n\ngo 1.21\n\nrequire dep.test/d v1.0.0\n' > go.mod
printf 'package main\n\nimport "dep.test/d"\n\nfunc main() { println(d.Name()) }\n' > main.go
export GOMODCACHE="$T/mod" GOPROXY="file://$T/proxy" GOSUMDB=off GOCACHE="$T/cache-mod"
go mod download
[ -f "$GOMODCACHE/cache/download/dep.test/d/@v/v1.0.0.zip" ] || fail "go mod download 没把 zip 放在 cache/download 下（模块缓存的布局变了？）"
bash "$PRUNE" zips "$GOMODCACHE" > /dev/null
[ ! -e "$GOMODCACHE/cache/download/dep.test/d/@v/v1.0.0.zip" ] || fail "prune.sh zips 没删掉 zip"
GOPROXY=off go build -o "$T/use.bin" . || fail "模块缓存删掉 zip 以后断网编不过：Go 现在编译也要 zip 了？go-cache 不能再删它"
# 对照：连解开的目录一起没了就该编不过，说明上一条真的查了模块缓存
chmod -R u+w "$GOMODCACHE" && rm -rf "$GOMODCACHE/dep.test"
if GOPROXY=off go build -o "$T/use.bin" . 2>/dev/null; then fail "模块源码目录删了、断网还能编：上一条断言没在查模块缓存"; fi

# 用法不对要报错
if bash "$PRUNE" prune "$GOCACHE" "$T/no-such-marker" 2>/dev/null; then fail "没有标记文件时 prune 应当报错"; fi
echo "go-cache test: ok（${all} 个条目裁到 ${kept} 个）"
