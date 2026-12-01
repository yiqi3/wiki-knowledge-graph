// test/memory-edit.test.mjs —— 记忆精确行编辑的「纯逻辑层」回归测试（不落盘）
//
// 这组测试守的是一条底线：**不会误改/误删用户的记忆文件**。
//   - find 必须整行完全一致且全文唯一；命中 0 行/≥2 行一律整批拒绝，不猜、不挑一行了事
//   - 非法 op / 空 ops / 空插入文本一律拒绝，绝不「猜一个意思」继续改
// 落盘（.bak、原子写、失败不写盘）的用例在 test/memory-edit-io.test.mjs。
import { test } from "node:test";
import assert from "node:assert/strict";
import { applyOps, formatChanges, MemoryEditError } from "../memory-edit.js";

// 断言抛出的是指定 code 的 MemoryEditError，并返回它以便继续查 details
function rejects(fn, code) {
  try {
    fn();
  } catch (e) {
    assert.ok(e instanceof MemoryEditError, `应抛 MemoryEditError，实际：${e && e.name}`);
    assert.equal(e.code, code);
    return e;
  }
  assert.fail(`期望抛出 ${code}，实际没有抛错`);
}

const BASE = "## 构建工具\n- **结论**：用 Vite\n- **更新**：2026-10-01\n";

// ---------- 校验阶段：非法输入一律拒绝 ----------

test("空 ops 数组被拒绝：NO_OPS", () => {
  assert.equal(rejects(() => applyOps(BASE, []), "NO_OPS").code, "NO_OPS");
  rejects(() => applyOps(BASE, undefined), "NO_OPS");
});

test("非法 op 名被拒绝：BAD_OP（不做猜测性映射）", () => {
  rejects(() => applyOps(BASE, [{ op: "update", find: "- **更新**：2026-10-01", text: "x" }]), "BAD_OP");
  rejects(() => applyOps(BASE, [{ find: "- **更新**：2026-10-01", text: "x" }]), "BAD_OP");
});

test("find 缺失 / 为空 / 超长被拒绝", () => {
  rejects(() => applyOps(BASE, [{ op: "delete" }]), "NO_FIND");
  rejects(() => applyOps(BASE, [{ op: "delete", find: "   " }]), "NO_FIND");
  rejects(() => applyOps(BASE, [{ op: "delete", find: "x".repeat(2001) }]), "FIND_TOO_LONG");
});

test("插入文本为空被拒绝：EMPTY_TEXT", () => {
  rejects(() => applyOps(BASE, [{ op: "replace", find: "- **结论**：用 Vite", text: "" }]), "EMPTY_TEXT");
  rejects(() => applyOps(BASE, [{ op: "append", text: "" }]), "EMPTY_TEXT");
});

// ---------- 定位阶段：找不到 / 歧义必须拒绝并给出线索 ----------

test("find 找不到 → NOT_FOUND，并返回候选行供调用方改写", () => {
  const e = rejects(() => applyOps(BASE, [{ op: "delete", find: "## 构建工具链" }]), "NOT_FOUND");
  assert.equal(e.details.find, "## 构建工具链");
  assert.ok(Array.isArray(e.details.candidates));
  assert.equal(e.details.candidates.length, 1);
  assert.equal(e.details.candidates[0].line, 1, "候选应指向第 1 行的「## 构建工具」");
  assert.equal(e.details.candidates[0].text, "## 构建工具");
});

test("find 命中多行 → AMBIGUOUS，并返回所有命中行号", () => {
  const dup = "## A\n- **结论**：x\n## B\n- **结论**：x\n";
  const e = rejects(() => applyOps(dup, [{ op: "replace", find: "- **结论**：x", text: "- **结论**：y" }]), "AMBIGUOUS");
  assert.deepEqual(e.details.lines, [2, 4]);
});

test("find 只做整行精确匹配：前缀相同的行不算命中", () => {
  // "- **结论**：用 Vite 更快" 与 find "- **结论**：用 Vite" 不是同一行，必须 NOT_FOUND
  const t = "## x\n- **结论**：用 Vite 更快\n";
  rejects(() => applyOps(t, [{ op: "delete", find: "- **结论**：用 Vite" }]), "NOT_FOUND");
});

// ---------- 应用阶段：五种 op 的正常行为 ----------

test("replace：只改命中行，其余行逐字节不动", () => {
  const r = applyOps(BASE, [{ op: "replace", find: "- **结论**：用 Vite", text: "- **结论**：用 Rollup" }]);
  assert.equal(r.text, "## 构建工具\n- **结论**：用 Rollup\n- **更新**：2026-10-01\n");
  assert.deepEqual(r.changes, [
    { op: "replace", line: 2, before: "- **结论**：用 Vite", after: ["- **结论**：用 Rollup"] },
  ]);
});

test("delete：删掉命中行，其余顺序不变", () => {
  const r = applyOps(BASE, [{ op: "delete", find: "- **更新**：2026-10-01" }]);
  assert.equal(r.text, "## 构建工具\n- **结论**：用 Vite\n");
  assert.deepEqual(r.changes, [{ op: "delete", line: 3, before: "- **更新**：2026-10-01", after: null }]);
});

test("insertBefore / insertAfter：插到命中行的前/后", () => {
  const before = applyOps(BASE, [{ op: "insertBefore", find: "- **更新**：2026-10-01", text: "- **文件**：a.js" }]);
  assert.equal(before.text, "## 构建工具\n- **结论**：用 Vite\n- **文件**：a.js\n- **更新**：2026-10-01\n");
  const after = applyOps(BASE, [{ op: "insertAfter", find: "- **结论**：用 Vite", text: "- **依据**：实测" }]);
  assert.equal(after.text, "## 构建工具\n- **结论**：用 Vite\n- **依据**：实测\n- **更新**：2026-10-01\n");
});

test("append：追加到末尾，且节间自动补一个空行", () => {
  const r = applyOps(BASE, [{ op: "append", text: "## 新主题\n- **结论**：x" }]);
  assert.equal(r.text, BASE + "\n## 新主题\n- **结论**：x\n");
  assert.equal(r.changes[0].op, "append");
  assert.equal(r.changes[0].line, 5, "补空行后新内容从第 5 行开始");
});

test("append 到空文件：不产生前导空行", () => {
  const r = applyOps("", [{ op: "append", text: "## 首个\n- **结论**：x" }]);
  assert.equal(r.text, "## 首个\n- **结论**：x\n");
});

test("多行 text 与 CRLF 归一：写入统一为 LF，末尾不堆空行", () => {
  const r = applyOps("## x\n", [{ op: "insertAfter", find: "## x", text: "- a\r\n- b\r\n\r\n" }]);
  assert.equal(r.text, "## x\n- a\n- b\n");
});

test("批量 op 按顺序作用在同一行数组上（后一条能看到前一条的结果）", () => {
  const r = applyOps(BASE, [
    { op: "replace", find: "- **结论**：用 Vite", text: "- **结论**：用 Rollup" },
    { op: "insertAfter", find: "- **结论**：用 Rollup", text: "- **依据**：实测" },
  ]);
  assert.equal(r.text, "## 构建工具\n- **结论**：用 Rollup\n- **依据**：实测\n- **更新**：2026-10-01\n");
});

test("formatChanges：给出人类可审的改/删/插清单", () => {
  const { changes } = applyOps(BASE, [
    { op: "replace", find: "- **结论**：用 Vite", text: "- **结论**：用 Rollup" },
    { op: "delete", find: "- **更新**：2026-10-01" },
  ]);
  const out = formatChanges(changes);
  assert.equal(out.length, 2);
  assert.match(out[0], /第 2 行 改/);
  assert.match(out[0], /旧「- \*\*结论\*\*：用 Vite」/);
  assert.match(out[1], /第 3 行 删/);
});
