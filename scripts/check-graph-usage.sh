#!/usr/bin/env bash
# check-graph-usage.sh —— 图谱影响面证据闸门（只对本轮未提交改动）。
#
# 触发条件：改动命中图谱中已存在的符号定义（函数/方法/类），且只限代码文件；
# 豁免：新增文件、新符号、测试文件、文档与配置、纯注释/空白改动（无符号区间相交）。
# 证据：kb_graph impact（按符号名）与 kb_changes impact（覆盖改动文件），
#       由工具写入 .git/repo-wiki/graph-usage.jsonl；未命中也要留一条查询记录。
# 未生成证据文件（新机制尚未在本仓库启用）时跳过并提示，不阻塞。
#
# 用法：bash scripts/check-graph-usage.sh [项目根]
# 退出码：0 = 通过或跳过；1 = 有阻塞项
set -uo pipefail

ROOT="${1:-.}"
cd "$ROOT" 2>/dev/null || { echo "错误：无法进入 $ROOT" >&2; exit 2; }
git rev-parse --show-toplevel >/dev/null 2>&1 || exit 0
[ -f wiki/project.db ] || { echo "  [跳过] 无 wiki/project.db"; exit 0; }

GIT="git -c core.quotePath=false"
common=$($GIT rev-parse --git-common-dir 2>/dev/null) || exit 0
case "$common" in /*) ;; *) common="$PWD/$common" ;; esac
usage="$common/repo-wiki/graph-usage.jsonl"
[ -f "$usage" ] || { echo "  [跳过] 图谱证据文件尚未生成（新机制启用后首次 kb_graph 调用会创建）"; exit 0; }

command -v python3 >/dev/null 2>&1 || { echo "  [跳过] 缺少 python3"; exit 0; }

python3 - "$PWD" "$usage" <<'PY'
import json, os, re, sqlite3, subprocess, sys
root, usage_path = sys.argv[1], sys.argv[2]
GIT = ["git", "-c", "core.quotePath=false"]
def git(*args):
    return subprocess.run(GIT + list(args), cwd=root, capture_output=True, text=True).stdout
CODE = {".go",".php",".py",".java",".js",".mjs",".cjs",".jsx",".ts",".tsx",".rs",".c",".h",
        ".cc",".cpp",".cxx",".hpp",".hh",".hxx",".cs",".rb",".sh",".bash",".hs",".scala",".sc"}
TEST_RE = re.compile(r"(_test\.go$|(^|/)test_[^/]*\.py$|(^|/)tests?/|\.test\.(ts|js|tsx|jsx)$|\.spec\.(ts|js)$)")
COMMENT_PREFIX = ("//", "/*", "*", "#", "<!--", "--", "{- ", ";")
def is_comment(text):
    t = text.strip()
    return any(t.startswith(p) for p in COMMENT_PREFIX)
STRING_RE = re.compile(r'"(?:\\.|[^"\\])*"|\'(?:\\.|[^\'\\])*\'|`[^`]*`')
def normalize(text):
    """去掉字符串字面量内容与空白，只保留代码骨架，用于判断是否仅改文案/格式化。"""
    return " ".join(STRING_RE.sub('""', text).split())
def changed_texts(diff):
    """返回删/加两侧的非空代码行骨架；注释、字符串与空白变化不参与判断。"""
    removed, added = [], []
    for line in diff.splitlines():
        if line.startswith("---") or line.startswith("+++"):
            continue
        if line.startswith("-"):
            body = line[1:]
            if body.strip() and not is_comment(body):
                removed.append(normalize(body))
        elif line.startswith("+"):
            body = line[1:]
            if body.strip() and not is_comment(body):
                added.append(normalize(body))
    return sorted(removed), sorted(added)
changed = [p for p in (git("diff","--name-only","HEAD").splitlines()+git("ls-files","--others","--exclude-standard").splitlines()) if p]
added = set(git("diff","--name-only","--diff-filter=A","HEAD").splitlines()) | set(git("ls-files","--others","--exclude-standard").splitlines())
last_commit = int(git("log","-1","--format=%ct").strip() or 0)
try:
    entries = [json.loads(l) for l in open(usage_path, encoding="utf-8") if l.strip()]
except Exception:
    entries = []
entries = [e for e in entries if int(e.get("time",0)) >= last_commit]
graph_entries = [e for e in entries if e.get("tool")=="kb_graph" and e.get("action")=="impact"]
change_entries = [e for e in entries if e.get("tool")=="kb_changes" and e.get("action")=="impact"]
db = sqlite3.connect(os.path.join(root, "wiki", "project.db"))
symbols = {}
for path, name, start, end in db.execute("select path,name,start_line,end_line from graph_nodes where kind='symbol'"):
    symbols.setdefault(path, []).append((name, start, end))
blockers = []
checked = 0
for path in changed:
    ext = os.path.splitext(path)[1].lower()
    if ext not in CODE or path in added or TEST_RE.search(path):
        continue
    syms = symbols.get(path)
    if not syms:
        continue
    diff = git("diff","-U0","HEAD","--",path)
    removed, added_lines = changed_texts(diff)
    if removed == added_lines:
        continue  # 只改了注释、空白或格式化，没有代码语义变化
    ranges = []
    for m in re.finditer(r"^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@", diff, re.M):
        for start, count in ((int(m.group(1)), int(m.group(2) or 1)), (int(m.group(3)), int(m.group(4) or 1))):
            if count == 0:
                ranges.append((start, start))
            else:
                ranges.append((start, start + count - 1))
    hit = []
    for name, start, end in syms:
        if any(a <= end and b >= start for a, b in ranges):
            hit.append(name)
    if not hit:
        continue
    checked += len(hit)
    for name in hit:
        ok = any(e.get("node") == name or (":" + name + ":") in str(e.get("node") or "") for e in graph_entries)
        if not ok:
            blockers.append("改了已有符号 %s（%s），缺少 kb_graph impact 证据" % (name, path))
    if not any(path in (e.get("files") or []) for e in change_entries):
        blockers.append("改了已有符号的文件 %s，缺少覆盖它的 kb_changes impact 证据" % path)
if not checked:
    print("  [通过] 无已存在符号被改动，无需图谱证据")
    sys.exit(0)
if blockers:
    for b in blockers:
        print("  [阻塞] " + b)
    print("  → 先 kb_graph impact（可加 direct: true），改完 kb_changes impact 复核；未命中也要留查询记录，不重复查")
    sys.exit(1)
print("  [通过] %d 个已存在符号的改动均有图谱影响面证据" % checked)
PY
