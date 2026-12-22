#!/usr/bin/env bash
# check-kb-sync.sh —— 知识库增量同步闸门。
#
# 职责：把「知识库变更已同步」从不可判定的口号，变成三条机械判据：
#   [1] 本轮改动的源码文件若被某张卡片的 source_files 引用 → 该卡片必须也在本轮改动里
#   [2] 本轮新增的源码文件必须被某张卡片的 source_files 覆盖（建卡或补字段）
#   [3] 卡片/页面里写的 file.go:NNN，NNN 不得超出该文件实际行数（防过期行号）
#
# 判据全部可机械判定，不依赖「这次算不算产生了新知识」的主观判断。
#
# 用法：
#   bash scripts/check-kb-sync.sh [项目根]
#
# 退出码：0 = 已同步（或无知识库）；1 = 有阻塞项；2 = 用法/环境错误
set -uo pipefail

ROOT="${1:-.}"
cd "$ROOT" 2>/dev/null || { echo "错误：无法进入 $ROOT" >&2; exit 2; }

WIKI_DIR="wiki"
KNOWLEDGE_DIR="$WIKI_DIR/knowledge"
IGNORE_FILE="$WIKI_DIR/.kb-sync-ignore"

R=$'\033[31m'; G=$'\033[32m'; Y=$'\033[33m'; C=$'\033[36m'; N=$'\033[0m'
BLOCK=0

echo "${C}== 知识库增量同步检查 ==${N}"

git rev-parse --show-toplevel >/dev/null 2>&1 || { echo "  ${Y}[跳过]${N} 不是 git 仓库，无法取本轮改动"; exit 0; }
[ -d "$KNOWLEDGE_DIR" ] || { echo "  ${Y}[跳过]${N} 无 $KNOWLEDGE_DIR（知识库未初始化）"; exit 0; }

# 中文路径默认会被 git 转义成 \346\250\252 形式，与卡片里的真实路径永远对不上 —— 必须关掉
GIT="git -c core.quotePath=false"

# ---------- 本轮改动范围 ----------
# 工作区相对 HEAD 的全部改动 + 未跟踪文件 = 本轮改动（每回合提交纪律下二者等价）
CHANGED=$( { $GIT diff --name-only HEAD 2>/dev/null; $GIT ls-files --others --exclude-standard 2>/dev/null; } | sort -u )
ADDED=$( { $GIT diff --name-only --diff-filter=A HEAD 2>/dev/null; $GIT ls-files --others --exclude-standard 2>/dev/null; } | sort -u )

CODE_RE='\.(go|php|js|mjs|cjs|ts|tsx|jsx|vue|py|sh|sql|java|rs)$'
TEST_RE='(_test\.go|(^|/)test_[^/]*\.py|(^|/)tests?/|\.test\.(ts|js|tsx|jsx)$|\.spec\.(ts|js)$)'

# 路径要当正则用，先把元字符转义（. 会匹配任意字符，路径里也常有 - + 等）
re_escape() { printf '%s' "$1" | sed 's/[][\.^$*+?(){}|/]/\\&/g'; }

is_ignored() {
  [ -f "$IGNORE_FILE" ] || return 1
  grep -qxF -- "$1" "$IGNORE_FILE" 2>/dev/null && return 0
  grep -qE -- "^[[:space:]]*$1[[:space:]]*$" "$IGNORE_FILE" 2>/dev/null && return 0
  return 1
}

CHANGED_CODE=""
for f in $CHANGED; do
  grep -qE "$CODE_RE" <<< "$f" || continue
  case "$f" in wiki/*|vendor/*|node_modules/*|bin/*|dist/*|build/*) continue ;; esac
  is_ignored "$f" && continue
  CHANGED_CODE="$CHANGED_CODE$f"$'\n'
done

# ---------- [1] 受影响卡片必须同轮更新 ----------
# 一次 grep 取回 knowledge 里所有 source_files 候选行（前缀 - 的列表行），
# 再按 CHANGED_CODE 的原顺序分组；单文件顺序仍等于原 grep -rl 的遍历顺序。
echo "${C}[1] 被改动源码引用的卡片，本轮是否同步更新${N}"
viol1=0
SRCS=(); SRC_FILES=(); declare -A SRC_IDX=()
while IFS= read -r s; do
  [ -n "$s" ] || continue
  [ -n "${SRC_IDX[$s]+x}" ] && continue
  SRC_IDX[$s]=${#SRCS[@]}
  SRCS+=("$s")
done <<< "$CHANGED_CODE"

batch1=1
for s in "${SRCS[@]}"; do
  case "$s" in *"'"*|*[[:space:]]*) batch1=0 ;; esac
done
if [ "$batch1" -eq 1 ] && [ "${#SRCS[@]}" -gt 0 ]; then
  declare -A CARD_SEEN=()
  while IFS= read -r -d '' card; do
    IFS= read -r line || [ -n "$line" ]
    t="$line"
    t="${t%"${t##*[![:space:]]}"}"      # 去尾空白
    t="${t#"${t%%[![:space:]]*}"}"      # 去头空白
    case "$t" in -*) t="${t#-}"; t="${t#"${t%%[![:space:]]*}"}" ;; *) continue ;; esac
    idx=""
    for c1 in "$t" "${t#\'}"; do
      for c2 in "$c1" "${c1%\'}"; do
        [ -n "${SRC_IDX[$c2]+x}" ] && { idx="${SRC_IDX[$c2]}"; break 2; }
      done
    done
    [ -n "$idx" ] || continue
    [ -n "${CARD_SEEN[$idx$'\037'$card]+x}" ] && continue
    CARD_SEEN[$idx$'\037'$card]=1
    SRC_FILES[$idx]="${SRC_FILES[$idx]:-}$card"$'\n'
  done < <(grep -rHZ -E '^[[:space:]]+-' "$KNOWLEDGE_DIR" --include='*.md' 2>/dev/null)
else
  for i in "${!SRCS[@]}"; do
    SRC_FILES[$i]=$(grep -rlE -- "^[[:space:]]+-[[:space:]]*'?$(re_escape "${SRCS[$i]}")'?[[:space:]]*$" "$KNOWLEDGE_DIR" --include='*.md' 2>/dev/null)
  done
fi
for i in "${!SRCS[@]}"; do
  src="${SRCS[$i]}"
  while IFS= read -r card; do
    [ -n "$card" ] || continue
    if grep -qxF -- "$card" <<< "$CHANGED"; then continue; fi
    printf "  ${R}[阻塞]${N} %s\n" "$card"
    printf "         └─ 引用了已改动文件 %s，但卡片本身未更新\n" "$src"
    # 定位卡片内需要检查的位置，避免逐张读整卡浪费 token。
    loc=$(grep -nE -- "^[[:space:]]+-[[:space:]]*'?$(re_escape "$src")'?[[:space:]]*$" "$card" 2>/dev/null | cut -d: -f1 | paste -sd, -)
    [ -n "$loc" ] && printf "            定位 source_files 行：L%s\n" "$loc"
    ranges=$(awk '/human-edited: start/{s=NR} /human-edited: end/{if(s) printf "%sL%d-L%d", sep, s, NR; sep="、"; s=0}' "$card" 2>/dev/null)
    [ -n "$ranges" ] && printf "            现有说明块：%s\n" "$ranges"
    viol1=$((viol1+1))
  done <<< "${SRC_FILES[$i]:-}"
done
[ "$viol1" -eq 0 ] && echo "  ${G}✓ 无遗漏${N}" || BLOCK=1
echo

# ---------- [2] 新增源码必须有卡片覆盖 ----------
echo "${C}[2] 新增源码文件是否被某张卡片覆盖${N}"
viol2=0
for f in $ADDED; do
  grep -qE "$CODE_RE" <<< "$f" || continue
  case "$f" in wiki/*|vendor/*|node_modules/*|bin/*|dist/*|build/*) continue ;; esac
  grep -qE "$TEST_RE" <<< "$f" && continue
  is_ignored "$f" && continue
  grep -rqE -- "^[[:space:]]+-[[:space:]]*'?$(re_escape "$f")'?[[:space:]]*$" "$KNOWLEDGE_DIR" --include='*.md' 2>/dev/null && continue
  printf "  ${R}[阻塞]${N} 新文件无卡片覆盖：%s\n" "$f"
  printf "         └─ 建新卡，或把该文件补进相关卡片的 source_files\n"
  viol2=$((viol2+1))
done
[ "$viol2" -eq 0 ] && echo "  ${G}✓ 无遗漏${N}" || BLOCK=1
echo

# ---------- [3] 行号引用是否越界 ----------
echo "${C}[3] 知识库里的 file.go:NNN 是否仍在该文件行数内${N}"
viol3=0; amb3=0
REFS=$(grep -rhoE --include='*.md' '[A-Za-z0-9_./-]+\.(go|php|js|mjs|cjs|ts|tsx|vue|py|sh|sql):[0-9]+' "$WIKI_DIR" 2>/dev/null | grep -v '/path/to/' | sort -u)
declare -A REAL=() LINES=()
declare -a MISS=()
while IFS= read -r ref; do
  [ -n "$ref" ] || continue
  p="${ref%:*}"
  [ -n "${REAL[$p]+x}" ] && continue
  if [ -f "$p" ]; then REAL[$p]="$p"; else MISS+=("$p"); fi
done <<< "$REFS"
# 卡片常只写裸文件名（response_part2.go:83）：按 basename 回查唯一真实路径，一次 ls-files 批量算完
TRACKED=$($GIT ls-files 2>/dev/null)
if [ "${#MISS[@]}" -gt 0 ]; then
  if printf '%s' "$TRACKED" | grep -q $'\t'; then
    # 文件名含制表符时批处理分隔符不可靠，退回逐条匹配
    for p in "${MISS[@]}"; do
      hits=$(printf '%s\n' "$TRACKED" | grep -E "(^|/)$(re_escape "$p")\$" 2>/dev/null)
      n=$(printf '%s\n' "$hits" | grep -c .)
      [ "$n" = "1" ] && REAL[$p]="$hits"
    done
  else
    while IFS=$'\t' read -r p hit; do REAL[$p]="$hit"; done < <(
      awk 'NR==FNR{ n++; p[n]=$0; b[n]=$0; sub(/.*\//,"",b[n]); next }
           { t=$0; bn=$0; sub(/.*\//,"",bn)
             for (i=1; i<=n; i++) if (b[i]==bn && (t==p[i] || (length(t)>length(p[i]) && substr(t,length(t)-length(p[i]),1)=="/" && substr(t,length(t)-length(p[i])+1)==p[i]))) { c[i]++; if (!(i in f)) f[i]=t } }
           END{ for (i=1; i<=n; i++) if (c[i]==1) print p[i] "\t" f[i] }' \
        <(printf '%s\n' "${MISS[@]}") <(printf '%s\n' "$TRACKED")
    )
  fi
fi
NEED=()
while IFS= read -r ref; do
  [ -n "$ref" ] || continue
  r="${REAL[${ref%:*}]:-}"
  [ -n "$r" ] || continue
  [ -n "${LINES[$r]+x}" ] && continue
  LINES[$r]=""; NEED+=("$r")
done <<< "$REFS"
if [ "${#NEED[@]}" -gt 0 ]; then
  declare -A NSET=()
  for r in "${NEED[@]}"; do NSET[$r]=1; done
  mapfile -t WC < <(printf '%s\0' "${NEED[@]}" | wc -l --files0-from=- 2>/dev/null)
  for ln in "${WC[@]}"; do
    [[ "$ln" =~ ^[[:space:]]*([0-9]+)[[:space:]]+(.*)$ ]] || continue
    r="${BASH_REMATCH[2]}"
    [ -n "${NSET[$r]+x}" ] && [ -z "${LINES[$r]:-}" ] && LINES[$r]="${BASH_REMATCH[1]}"
  done
  for r in "${NEED[@]}"; do
    [ -n "${LINES[$r]:-}" ] || LINES[$r]=$(wc -l < "$r" 2>/dev/null)
  done
fi
while IFS= read -r ref; do
  [ -n "$ref" ] || continue
  path="${ref%:*}"; line="${ref##*:}"
  real="${REAL[$path]:-}"
  if [ -z "$real" ]; then
    case "$path" in */*) printf "  ${Y}[提示]${N} %s 对应文件已不存在（卡片可能过期）\n" "$ref"; amb3=$((amb3+1)) ;; esac
    continue
  fi
  total="${LINES[$real]:-}"
  [ -n "$total" ] || continue
  if [ "$line" -gt "$total" ] 2>/dev/null; then
    printf "  ${R}[阻塞]${N} %s → %s 只有 %s 行（越界）\n" "$ref" "$real" "$total"
    viol3=$((viol3+1))
  fi
done <<< "$REFS"
[ "$amb3" -gt 0 ] && echo "  ${Y}（提示项不阻塞：多为示例路径，人工确认即可）${N}"
[ "$viol3" -eq 0 ] && echo "  ${G}✓ 无越界行号${N}" || BLOCK=1
echo

# ---------- [4] 已有卡片是否只追加说明块而不改原文 ----------
echo "${C}[4] 受影响卡片是否原地修改而非只追加补丁${N}"
viol4=0
while IFS= read -r card; do
  [ -n "$card" ] || continue
  case "$card" in wiki/knowledge/*.md) ;; *) continue ;; esac
  # 新卡（未跟踪）没有旧内容可改，不在此判据内。
  $GIT ls-files --error-unmatch -- "$card" >/dev/null 2>&1 || continue
  diff=$($GIT diff -U0 HEAD -- "$card" 2>/dev/null)
  add_blocks=$(printf '%s\n' "$diff" | grep -c '^+.*human-edited: start id=')
  add_other=$(printf '%s\n' "$diff" | grep -E '^\+' | grep -v '^\+\+\+' | grep -vc 'human-edited:')
  del_lines=$(printf '%s\n' "$diff" | grep -c '^-' )
  del_lines=$((del_lines - 1))  # 去掉 --- 行
  [ "$del_lines" -lt 0 ] && del_lines=0
  # 卡片原本没有说明块时，首次补充说明属于正常情况，不算补丁堆积。
  head_blocks=$($GIT show HEAD:"$card" 2>/dev/null | grep -c 'human-edited: start id=' || true)
  if [ "$head_blocks" -gt 0 ] && [ "$add_blocks" -gt 0 ] && [ "$del_lines" -eq 0 ] && [ "$add_other" -le 4 ]; then
    printf "  ${R}[阻塞]${N} %s 只追加了 %s 个 human-edited 说明块，未改原文\n" "$card" "$add_blocks"
    printf "         └─ 合并进已有说明块或原地修改对应段落，不要继续堆补丁\n"
    viol4=$((viol4+1))
  fi
done < <(printf '%s\n' "$CHANGED" | grep '^wiki/knowledge/.*\.md$')
[ "$viol4" -eq 0 ] && echo "  ${G}✓ 无纯追加补丁${N}" || BLOCK=1
echo

if [ "$BLOCK" -eq 0 ]; then
  echo "${G}== 知识库已同步 ==${N}"
  exit 0
fi
echo "${R}== 知识库未同步，先补卡片再提交 ==${N}"
echo "  ${Y}确实无需建卡的文件，写进 $IGNORE_FILE（一行一个路径，随仓库提交可见）${N}"
exit 1
