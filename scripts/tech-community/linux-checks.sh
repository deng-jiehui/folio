#!/bin/bash
# 只对这里给出的合成输入做只读核对，禁止从帖子或数据集执行命令。
set -eu
export LC_ALL=C.UTF-8
check() {
    if [[ "$2" != "$3" ]]; then
        printf '不符 %s  预期 %q  实际 %q\n' "$1" "$2" "$3"
        exit 1
    fi
    printf '%s  %q\n' "$1" "$3"
}
wc --version | head -n 1
check 'wc -l' 1 "$(printf 'a\nb' | wc -l)"
check 'sort | uniq' $'ada\nbob' "$(printf 'bob\nada\nbob\n' | sort | uniq)"
check 'cut -s -f 3' 3 "$(printf 'No fields\n1\t2\t3\n' | cut -s -f 3)"
false | true
check 'default' 0 "$?"
set -o pipefail
rc=0
false | true || rc="$?"
check 'pipefail' 1 "$rc"
check 'tail -n +3' C "$(printf 'A\nB\nC\n' | tail -n +3)"
check 'pwd -P' /usr/bin "$(cd /bin && pwd -P)"
check 'head -n -2' A "$(printf 'A\nB\nC\n' | head -n -2)"
check 'tr -s' 'X Y' "$(printf 'X   Y\n' | tr -s ' ')"
check '2>&1' 'notice' "$(bash -c 'echo notice >&2' 2>&1 >/dev/null)"
check 'wc -c' 3 "$(printf '字' | wc -c)"
check 'wc -m' 1 "$(printf '字' | wc -m)"
check 'xargs' once "$(printf '' | xargs echo once)"
check 'xargs -r' '' "$(printf '' | xargs -r echo unexpected)"
check 'comm -12' b "$(comm -12 <(printf 'a\nb\n') <(printf 'b\nc\n'))"
check 'sort -V' $'v8\nv10' "$(printf 'v10\nv8\n' | sort -V)"
check 'sort -s -k1,1' $'a y\na b' "$(printf 'a y\na b\n' | sort -s -k1,1)"
check 'nl -ba' $'1\n2\n3' "$(printf 'N\n\nY\n' | nl -ba | cut -f1 | tr -d ' ')"
check 'grep -o' $'ab\nab' "$(printf 'abcabc\n' | grep -o ab)"
exit 0
