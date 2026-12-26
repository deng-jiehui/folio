#!/bin/sh
# 仅在隔离且无网络的 Debian 容器中使用，测试数据全部位于新建临时目录。
set -eu
work=$(mktemp -d)
cd "$work"
dpkg-deb -x /package.deb tools
ln -s "$work/tools/usr/bin/fdfind" "$work/fd"
export PATH="$work:$PATH"
mkdir -p example/.git example/node_modules
cd example
printf 'node_modules/\n' > .gitignore
printf 'demo\n' > node_modules/app.log

find --version | head -n 1
fd --version
printf '$ cat .gitignore\n'
cat .gitignore
printf '$ find . -name %s\n' "'*.log'"
find . -name '*.log'
printf '$ fd -e log\n'
fd -e log
printf '$ fd --no-ignore -e log\n'
fd --no-ignore -e log
test "$(find . -name '*.log')" = "./node_modules/app.log"
test -z "$(fd -e log)"
test "$(fd --no-ignore -e log | sed 's,^./,,')" = "node_modules/app.log"
