// lib/memory-edit-ops.mjs —— 记忆精确行编辑的「纯逻辑层」（不碰磁盘，可脱离文件系统单测）
// 职责：校验 op 形状、在原文行数组上定位**唯一命中行**、按 op 改/删/前插/后插/末尾追加，最后产出变更清单。
// 安全闸：每个 find 必须在文件里**恰好命中 1 行** —— 命中 0 行（找不到）或 ≥2 行（歧义）一律整批拒绝，
//   不猜、不模糊匹配；返回值给出候选行号供调用方（AI）改写 find 后重试。
// 禁止「把整份文件重新生成再整体写回」：任何 op 都作用在原文的行数组上，其余行原样保留。
// 磁盘相关（读既有内容 / .bak 备份 / 临时文件 rename 原子写）留在 memory-edit.js，本文件只做纯函数变换。

// ---------- 限额与白名单（外部输入一律校验） ----------

const OPS = new Set(["replace", "delete", "insertAfter", "insertBefore", "append"]);
const MAX_OPS = 200; // 单次最多编辑条数，防超大 payload
const MAX_FIND = 2000; // 单条 find 最大字符数
const MAX_TEXT = 20000; // 单条插入/替换文本最大字符数

// 编辑失败：带稳定 code 与细节，供上层拼可读错误（不暴露堆栈）
export class MemoryEditError extends Error {
  constructor(code, message, details = {}) {
    super(message);
    this.name = "MemoryEditError";
    this.code = code;
    this.details = details;
  }
}

// 文本 → 逻辑行；统一约定：文件末尾恰好一个换行符（写回时补齐，中间内容不动）
function toLines(text) {
  if (text === "") return [];
  const lines = text.split("\n");
  if (lines[lines.length - 1] === "") lines.pop();
  return lines;
}

// 插入文本 → 行数组（不允许空插入，避免产生无意义空行堆积）
function textToLines(text, where) {
  if (typeof text !== "string" || text === "") {
    throw new MemoryEditError("EMPTY_TEXT", `${where} 缺少 text（插入/替换内容不能为空）`);
  }
  if (text.length > MAX_TEXT) {
    throw new MemoryEditError("TEXT_TOO_LONG", `${where} 文本过长（${text.length} > ${MAX_TEXT}）`);
  }
  return text.replace(/\r\n/g, "\n").replace(/\n+$/, "").split("\n");
}

// 找不到时的候选行：按 CJK 二元组 + ASCII 整词重叠挑最像的几行，帮调用方改对 find
function similarLines(lines, find, top = 3) {
  const grams = (s) => {
    const out = [];
    for (const seg of (s.match(/[\u4e00-\u9fff]+/g) || [])) {
      for (let i = 0; i < seg.length - 1; i++) out.push(seg.slice(i, i + 2));
    }
    for (const w of (s.match(/[a-z0-9_]+/gi) || [])) if (w.length >= 2) out.push("w:" + w.toLowerCase());
    return out;
  };
  const gf = new Set(grams(find));
  if (gf.size === 0) return [];
  return lines
    .map((line, i) => {
      const gl = grams(line);
      if (gl.length === 0) return null;
      let hit = 0;
      for (const g of gl) if (gf.has(g)) hit++;
      return { line: i + 1, text: line, score: hit / gf.size };
    })
    .filter((x) => x && x.score > 0)
    .sort((a, b) => b.score - a.score)
    .slice(0, top);
}

// ---------- 校验阶段：先把整批 op 的形状与单条 op 名拦住，再动任何一行 ----------

// 校验一批 op 的整体形状（必须是非空数组，条数有上限）
function assertOps(ops) {
  if (!Array.isArray(ops) || ops.length === 0) {
    throw new MemoryEditError("NO_OPS", "edits 必须是非空数组");
  }
  if (ops.length > MAX_OPS) {
    throw new MemoryEditError("TOO_MANY_OPS", `edits 条数过多（${ops.length} > ${MAX_OPS}）`);
  }
}

// 校验单条 op 的 op 名并返回它；非法 op 一律拒绝，不做任何猜测性映射
function opKind(op, at) {
  const kind = String(op.op || "");
  if (!OPS.has(kind)) {
    throw new MemoryEditError("BAD_OP", `${at}.op 非法：「${kind}」（允许 ${[...OPS].join(" / ")}）`);
  }
  return kind;
}

// 定位 find 的**唯一**命中行下标；0 行给候选、≥2 行给行号，绝不挑一行了事
function findUniqueLine(lines, find, at) {
  if (typeof find !== "string" || find.trim() === "") {
    throw new MemoryEditError("NO_FIND", `${at} 缺少 find（要精确匹配的整行原文）`);
  }
  if (find.length > MAX_FIND) {
    throw new MemoryEditError("FIND_TOO_LONG", `${at}.find 过长（${find.length} > ${MAX_FIND}）`);
  }
  const hits = [];
  for (let n = 0; n < lines.length; n++) if (lines[n] === find) hits.push(n);
  if (hits.length === 0) {
    throw new MemoryEditError("NOT_FOUND", `${at} 的 find 在文件中找不到（要求整行完全一致）`, {
      find, candidates: similarLines(lines, find),
    });
  }
  if (hits.length > 1) {
    throw new MemoryEditError("AMBIGUOUS", `${at} 的 find 命中 ${hits.length} 行（要求唯一），请补足上下文使其唯一`, {
      find, lines: hits.map((n) => n + 1),
    });
  }
  return hits[0];
}

// ---------- 应用阶段：每种 op 只改命中处，返回一条变更记录 ----------

// append：不需要 find，直接追加到文件末尾（用于新增主题节）；沿用文件既有风格，节间补一个空行
function applyAppend(lines, op, at) {
  const add = textToLines(op.text, at);
  if (lines.length > 0 && lines[lines.length - 1].trim() !== "") lines.push("");
  const from = lines.length + 1;
  lines.push(...add);
  return { op: "append", line: from, before: null, after: add };
}

// 定位类 op：delete / replace / insertBefore / insertAfter（都要先找到唯一命中行）
function applyAtLine(lines, op, at, kind) {
  const idx = findUniqueLine(lines, op.find, at);
  const before = lines[idx];
  if (kind === "delete") {
    lines.splice(idx, 1);
    return { op: kind, line: idx + 1, before, after: null };
  }
  const add = textToLines(op.text, at);
  if (kind === "replace") lines.splice(idx, 1, ...add);
  else if (kind === "insertAfter") lines.splice(idx + 1, 0, ...add);
  else lines.splice(idx, 0, ...add);
  return { op: kind, line: idx + 1, before: kind === "replace" ? before : null, after: add };
}

// ---------- 核心：对原文行数组应用一批编辑（原子：任一 op 失败则整批不生效） ----------

export function applyOps(text, ops) {
  assertOps(ops);
  const lines = toLines(text);
  const changes = [];
  for (let i = 0; i < ops.length; i++) {
    const op = ops[i] && typeof ops[i] === "object" ? ops[i] : {};
    const at = `edits[${i}]`;
    const kind = opKind(op, at);
    changes.push(kind === "append" ? applyAppend(lines, op, at) : applyAtLine(lines, op, at, kind));
  }
  const next = lines.length ? lines.join("\n") + "\n" : "";
  return { text: next, changes };
}

// ---------- 变更清单（人类可审：删了哪几行、加了哪几行） ----------

function clip(s, n = 60) {
  const one = String(s).replace(/\n/g, "⏎");
  return one.length > n ? one.slice(0, n) + "…" : one;
}

export function formatChanges(changes) {
  const label = {
    replace: "改", delete: "删", insertAfter: "后插", insertBefore: "前插", append: "末尾追加",
  };
  return changes.map((c) => {
    const head = `- 第 ${c.line} 行 ${label[c.op] || c.op}`;
    const del = c.before ? `，旧「${clip(c.before)}」` : "";
    const add = c.after ? `，新「${c.after.map((l) => clip(l, 40)).join("⏎")}」` : "";
    return head + del + add;
  });
}
