// lib/prepare/drift-hint.mjs —— 知识库漂移的可执行文案
//
// 为什么单独成文件：与 gap-hint.mjs 同理，判定会随数据变、文案会随措辞变，
// 混在一起两者互相拖累。
//
// ⚠ 本文件最容易被忽略的约束：**文案会进上下文预算**。
// 初版每条提示都写满「注意 kb_index 不产生知识」+ 全部未覆盖目录，
// 实测让 kb_search 返回从 2244 字节涨到 4951 字节（drift 占 54%），
// 而真正的检索结果只有 299 字节（6%）——有效信号被提示稀释，
// 主观感受就是「项目用越久 AI 越笨」。
// 因此所有文案必须遵守两条：**说清下一步、不复述已知信息**。
// 重复提示的抑制在 drift.mjs（session 级缓存），本文件只管单次措辞。

// 未初始化：这是最容易被误导的状态。
// 实测反例：kb_search 在索引不存在时返回「请运行 kb_index 构建」，
// AI 照做后 kb_index 成功（added:3），再检索得到 total:1 且零命中，
// 于是它以为「知识库建好了、只是没有相关内容」——而真正该做的是建卡片。
// 文案必须显式拆掉这个误解，否则问题会一直复现。
function notInitializedHint(d) {
  const dirs = d.dirs || [];
  const top = dirs.slice(0, 3).map((x) => `${x.dir}/（${x.count}）`).join("、");
  return (
    "【知识库未建立】无任何知识产物。注意 kb_index 只索引源码、不产生知识（跑成功≠库有内容）。"
    + (d.sourceTotal > 0
      ? `已扫到 ${d.sourceTotal} 个源码文件，目录：${top}${dirs.length > 3 ? " 等" : ""}。`
      : "未扫到源码文件，请确认 targetPath。")
    + "下一步：kb_scan_project 规划模块树 → kb_write_card 建卡 → kb_write_index_yaml → kb_index。"
  );
}

// 有知识库但没建快照基线：无法判断是否过期。
// 必须说清「这不是没有变更」，否则 agent 会把「检测不了」当成「没问题」。
function noBaselineHint(d) {
  return (
    `【无法判断是否过期】知识库已有 ${d.cardCount} 张卡片，但无快照基线。`
    + "这不代表知识库是最新的。下一步：调一次 kb_check_changes 建基线。"
  );
}

// 已过期：变更清单 + 受影响产物，两者都要给。
// 只给「代码变了」不够——AI 不知道改哪个知识文件，就会跳过。
//
// ⚠ 数字口径：drift.mjs 会把清单截断到前 50 条（返回体预算，见那边的 DRIFT_LIST_LIMIT），
// 所以「等 N 个」必须读 *Total 字段，不能读 arr.length——
// 否则 1143 处变更会被写成「等 50 个」，这是对调用方的误导。
function staleHint(d) {
  const c = d.changes || {};
  const totalOf = (key) => {
    const t = c[key + "Total"];
    return typeof t === "number" ? t : (c[key] || []).length;
  };
  const line = (label, key) => {
    const arr = c[key] || [];
    const n = totalOf(key);
    if (n === 0) return "";
    return `${label} ${arr.slice(0, 5).join(", ")}${n > arr.slice(0, 5).length ? ` 等 ${n} 个` : ""}。`;
  };
  const parts = ["【知识库已过期】源码变更未同步到知识库："];
  parts.push(
    [line("修改：", "changed"), line("新增：", "added"), line("删除：", "removed")]
      .filter(Boolean).join("")
  );
  const affected = d.affectedProducts || [];
  if (affected.length > 0) {
    parts.push(
      "受影响产物（结论可能已与代码不符）："
      + affected.slice(0, 4).map((a) => a.product).join("、")
      + `${affected.length > 4 ? ` 等 ${affected.length} 个` : ""}。`
    );
  } else {
    parts.push("无现有产物引用这些文件——这些代码在知识库里完全没有记录，需要新增而非修改。");
  }
  parts.push("下一步：读上述产物与源码，用 kb_write_card / kb_write_wiki 更新。");
  return parts.join("");
}

// 有缺口：代码没变，但有源码从未被任何产物引用。
// 这是「知识库里没有、但项目代码有」的那一半，也是 agent 最容易忽略的一半——
// 因为没有「变更」事件提醒它，只能靠覆盖率信号。
// 注意只给 top 目录 + 总数：列全清单会把上下文吃光（见文件头说明）。
function gapHint(d) {
  const dirs = d.uncoveredDirs || [];
  if (dirs.length === 0) return "";
  const list = dirs.slice(0, 4)
    .map((x) => `${x.dir}/${x.suggestedModule ? `（模块 ${x.suggestedModule}）` : ""}`)
    .join("、");
  return (
    `【知识库有缺口】覆盖率 ${d.coverage}，${d.uncoveredTotal} 个源码文件无任何知识产物引用，`
    + `涉及 ${dirs.length} 个目录：${list}${dirs.length > 4 ? " 等" : ""}。`
    + "这不代表项目没相关知识，只代表没建映射——但这些文件确实缺卡片。"
    + "下一步：读源码后按目录 kb_write_card 补卡。"
  );
}

// 主入口：按优先级拼装。多个事实可以并存（既过期又有缺口），全部如实给出。
export function driftHintOf(d) {
  const parts = [];
  if (d.status === "not_initialized") {
    // 未建库时不再追加「有缺口」：此时「未覆盖」等于「整个仓库」，
    // 两段话说的是同一件事，重复只会让 agent 更难抓重点。
    parts.push(notInitializedHint(d));
  } else {
    if (d.status === "no_baseline") parts.push(noBaselineHint(d));
    if (d.status === "stale" || (d.changes && d.changes.total > 0)) parts.push(staleHint(d));
    parts.push(gapHint(d));
  }
  return parts.filter(Boolean).join(" ");
}
