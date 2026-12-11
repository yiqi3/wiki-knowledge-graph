// test/list-cap.test.mjs —— 长清单截断（返回体预算）
//
// 守的是实测事故：api.yiqion.cn 积压 1143 处变更时，kb_check_changes 与漂移检测
// 的返回体 45.8KB，其中 38.9KB 是文件名清单（85%），真正可执行的
// 「受影响产物」只有 2.4KB。清单越长，项目越大越慢越贵，而 agent 一次
// 只看前几十条就能动手。
//
// 两条硬约束必须钉死：
//   ① 总数如实给出——不能让调用方把「只给了 50 条」误读成「一共只有 50 条」；
//   ② 字段类型不变——旧调用方读 .changed 仍拿到数组，不会崩。
import { test } from "node:test";
import assert from "node:assert/strict";
import { capList, capChangeLists, capAffected } from "../lib/list-cap.mjs";

test("capList：未超上限时原样返回，不做任何改动", () => {
  const arr = ["a", "b", "c"];
  const [kept, dropped] = capList(arr, 5);
  assert.deepEqual(kept, arr);
  assert.equal(dropped, 0);
});

test("capList：超上限时截断并给出被截掉的数量", () => {
  const arr = Array.from({ length: 120 }, (_, i) => "f" + i);
  const [kept, dropped] = capList(arr, 50);
  assert.equal(kept.length, 50);
  assert.equal(kept[0], "f0");
  assert.equal(kept[49], "f49");
  assert.equal(dropped, 70);
});

test("capList：边界值不越界（0 / 负数 / 非数组）", () => {
  assert.deepEqual(capList(["a"], 0), [[], 1]);
  assert.deepEqual(capList(["a", "b"], -3), [[], 2]);
  assert.deepEqual(capList(null, 5), [[], 0]);
  assert.deepEqual(capList(undefined, 5), [[], 0]);
});

test("capChangeLists：总数用 *Total 如实给出，不得让调用方以为只有 50 条", () => {
  const changes = {
    changed: Array.from({ length: 690 }, (_, i) => "c" + i),
    added: Array.from({ length: 396 }, (_, i) => "a" + i),
    removed: Array.from({ length: 57 }, (_, i) => "r" + i),
  };
  const out = capChangeLists(changes, 50);
  // 展示被截断
  assert.equal(out.changed.length, 50);
  assert.equal(out.added.length, 50);
  assert.equal(out.removed.length, 50);
  // 总数一个都不能少——这是本模块存在的唯一理由
  assert.equal(out.changedTotal, 690);
  assert.equal(out.addedTotal, 396);
  assert.equal(out.removedTotal, 57);
  // 截断事实必须显式说明，且带可执行的取全量方式
  assert.ok(out.truncated, "必须有 truncated 字段");
  assert.equal(out.truncated.changed, 640);
  assert.equal(out.truncated.added, 346);
  assert.equal(out.truncated.removed, 7);
  assert.match(out.truncatedNote, /scope/);
});

test("capChangeLists：没有截断时不产出 truncated 噪音", () => {
  const out = capChangeLists({ changed: ["a"], added: [], removed: [] }, 50);
  assert.equal(out.truncated, undefined);
  assert.equal(out.truncatedNote, undefined);
  assert.deepEqual(out.changed, ["a"]);
  assert.equal(out.changedTotal, 1);
});

test("capChangeLists：字段类型不变，旧调用方读 .changed 仍是数组", () => {
  const out = capChangeLists({ changed: ["a", "b"], added: ["c"], removed: [] }, 50);
  for (const k of ["changed", "added", "removed"]) {
    assert.ok(Array.isArray(out[k]), k + " 必须仍是数组");
  }
});

test("capAffected：截断信息放顶层，不得污染「源码路径」这层映射", () => {
  // 分类对象是以源码路径为键的映射；若把 truncated 塞进去，
  // 会被误读成一个叫 truncated 的源码文件
  const affected = {
    changed: Object.fromEntries(
      Array.from({ length: 80 }, (_, i) => ["src/f" + i + ".js", ["卡" + i + ".md"]]),
    ),
    added: {},
    removed: {},
  };
  const out = capAffected(affected, 50);
  assert.equal(Object.keys(out.changed).length, 50);
  assert.equal(out.changed.truncated, undefined, "truncated 不得混进源码映射");
  assert.ok(out.truncated, "truncated 必须在顶层");
  assert.equal(out.truncated.changed.entries, 30);
});

test("capAffected：单个源码被很多产物引用时也要截", () => {
  const affected = {
    changed: { "src/hot.js": Array.from({ length: 70 }, (_, i) => "p" + i + ".md") },
    added: {},
    removed: {},
  };
  const out = capAffected(affected, 50);
  assert.equal(out.changed["src/hot.js"].length, 50);
  assert.equal(out.truncated.changed.products, 20);
});
