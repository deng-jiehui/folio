#!/bin/bash
# 只运行这些固定且无写入的样例，不解析数据库、帖文或评测集里的代码。
set -euo pipefail
export LC_ALL=C.UTF-8
validate_output() {
    if [[ "$2" != "$3" ]]; then
        printf '不符 %s，预期 %q，实际 %q\n' "$1" "$2" "$3"
        exit 1
    fi
    printf '%s  %q\n' "$1" "$3"
}
grep --version | head -n 1
date --version | head -n 1
validate_output 'grep -n' '2:WARN' "$(printf 'ok\nWARN\n' | grep -n WARN)"
validate_output 'grep -m 2' $'WARN1\nWARN2' "$(printf 'WARN1\nWARN2\nWARN3\n' | grep -m 2 WARN)"
validate_output 'paste' $'张\tA\n周\t' "$(paste <(printf '张\n周\n') <(printf 'A\n'))"
validate_output 'basename' job.txt "$(basename /var/log/job.txt)"
validate_output 'dirname' /var/log "$(dirname /var/log/job.txt)"
validate_output 'readlink -f' /usr/bin "$(readlink -f /bin)"
validate_output 'env' 'C C.UTF-8' "$(env LC_ALL=C sh -c 'printf %s "$LC_ALL"') $LC_ALL"
validate_output 'od -An -tx1' 410d "$(printf 'A\r' | od -An -tx1 | tr -d ' ')"
validate_output 'seq -w' 01 "$(seq -w 1 12 | head -n 1)"
validate_output 'tac' $'b\na' "$(printf 'a\nb\n'|tac)"
rc=0
printf 'a\nb\n' | sort -c || rc="$?"
validate_output 'sort -c sorted' 0 "$rc"
printf 'b\na\n' | sort -c 2>/dev/null || rc="$?"
validate_output 'sort -c unsorted' 1 "$rc"
sort -c /no-file-here-123 2>/dev/null || rc="$?"
validate_output 'sort -c file error' 2 "$rc"
validate_output 'expand -t 4' 'a   b' "$(printf 'a\tb\n'|expand -t 4)"
validate_output 'whoami' "$(id -un)" "$(whoami)"
validate_output 'date +%F' '2025-01-03' "$(date -d 2025-01-03 +%F)"
validate_output 'date +%Y%m%d' '20250103' "$(date -d 2025-01-03 +%Y%m%d)"
rc=0
timeout 0.05s sleep 0.3 || rc="$?"
validate_output 'timeout deadline' 124 "$rc"
rc=0
timeout 2s sh -c 'exit 124' || rc="$?"
validate_output 'timeout command' 124 "$rc"
validate_output 'fold -s' $'a b \ncd' "$(printf 'a b cd\n' | fold -s -w 4)"

# 第五套样例采用独立输入和容器自带的只读文件。
printf '第五套样例\n'
validate_output 'id -u' '0' "$(id -u)"
validate_output 'id -Gn' 'root' "$(id -Gn)"
IFS= read -r value <<< '  x\y  '
validate_output 'read -r' '  x\y  ' "$value"
validate_output '命令替换' $'x\ny' "$(printf 'x\ny\n\n')"
validate_output 'stat 权限' '644' "$(stat -c %a /etc/debian_version)"
validate_output 'stat 字节数' "$(wc -c </etc/debian_version)" "$(stat -c %s /etc/debian_version)"
rc=0
realpath -e /xns-no-such-entry 2>/dev/null || rc="$?"
validate_output 'realpath -e' 1 "$rc"
name=''
validate_output '参数展开' 'guest:' "${name:-guest}:${name-guest}"
validate_output 'ls -d' /bin "$(ls -d /bin)"
validate_output 'sort -V' $'v2\nv10' "$(printf 'v10\nv2\n' | sort -V)"
validate_output 'type -t' builtin "$(type -t cd)"
validate_output 'wc -w' 2 "$(printf 'a  b\n' | wc -w)"
validate_output 'wc -L' 9 "$(printf 'a\tb\n' | wc -L)"
mapfile -t rows < <(printf 'red\nblue\n')
validate_output 'mapfile -t' blue "${rows[1]}"
validate_output 'ls -a' $'.\n..' "$(ls -a /etc | head -n 2)"
validate_output 'ls -A' 0 "$(ls -A /etc | grep -cxE '\.{1,2}' || true)"
validate_output 'nproc' 1 "$(nproc | grep -cE '^[1-9][0-9]*$')"
validate_output 'numfmt' 2097152 "$(numfmt --from=iec 2M)"
