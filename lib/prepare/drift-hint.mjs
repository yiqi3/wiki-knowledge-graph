// lib/prepare/drift-hint.mjs —— 知识库漂移的可执行文案
//
// 为什么单独成文件：与 gap-hint.mjs 同理，判定会随数据变、文案会随措辞变，
// 混在一起两者互相拖累。
//
// 措辞铁律（这是本文件唯一必须守住的东西）：
//   每条提示都必须回答「agent 下一步做什么」，且动作要具体到文件名。
//   只说「知识库可能过期」等于没说——AI 会把它当成噪音跳过，
//   这正是修复前「AI 不主动更新知识库」的直接原因。

// 未初始化：这是最容易被误导的状态。
// 实测反例：kb_search 在索引不存在时返回「请运行 kb_index 构建」，
// AI 照做后 kb_index 成功（added:3），再检索得到 total:1 且零命中，
// 于是它以为「知识库建好了、只是没有相关内容」——而真正该做的是建卡片。
// 文案必须显式拆掉这个误解，否则问题会一直复现。
function notInitializedHint(d) {
  const dirs = d.dirs || [];
  const top = dirs.slice(0, 6).map((x) => `${x.dir}/（${x.count} 个）`).join("、");
  return (
    "【知识库未建立】该仓库没有任何知识产物（卡片/页面/记忆），本次检索得不到任何项目知识。"
    + "注意：kb_index 只索引源码、不产生知识，运行它不会让这里出现知识——"
    + "它跑成功只说明索引建好了，不代表知识库有内容。"
    + (d.sourceTotal > 0
      ? `已扫到 ${d.sourceTotal} 个源码文件，按目录分布：${top}${dirs.length > 6 ? " 等" : ""}。`
      : "当前目录下也没扫到源码文件，请确认 targetPath 指向仓库根。")
    + "可执行：按上述目录用 kb_write_card 建卡片（先 kb_scan_project 规划模块树），"
    + "再 kb_write_module_yaml / kb_write_index_yaml 建模块表，最后 kb_index 建索引。"
  );
}

// 有知识库但没建快照基线：无法判断是否过期。
// 必须说清「这不是没有变更」，否则 agent 会把「检测不了」当成「没问题」。
function noBaselineHint(d) {
  return (
    `【无法判断是否过期】知识库已有 ${d.cardCount} 张卡片，但还没有文件快照基线，`
    + "因此本次无法判断源码是否已变更。这不代表知识库是最新的。"
    + "可执行：调用一次 kb_check_changes 建立基线（首轮只建基线不报变更），之后的检索就能检测漂移。"
  );
}

// 已过期：变更清单 + 受影响产物，两者都要给。
// 只给「代码变了」不够——AI 不知道改哪个知识文件，就会跳过。
function staleHint(d) {
  const c = d.changes || {};
  const parts = ["【知识库已过期】上次建基线后有源码变更未被同步到知识库："];
  const line = (label, arr) => (arr && arr.length
    ? `${label} ${arr.slice(0, 8).join(", ")}${arr.length > 8 ? ` 等 ${arr.length} 个` : ""}。`
    : "");
  parts.push(
    [line("修改：", c.changed), line("新增：", c.added), line("删除：", c.removed)]
      .filter(Boolean).join("")
  );
  const affected = d.affectedProducts || [];
  if (affected.length > 0) {
    parts.push(
      "受影响的现有知识产物（结论可能已与代码不符，需核对后更新）："
      + affected.slice(0, 6).map((a) => `${a.product}（因 ${a.sources.join(", ")}）`).join("；")
      + `${affected.length > 6 ? ` 等 ${affected.length} 个` : ""}。`
    );
  } else {
    parts.push(
      "没有现有产物引用这些变更文件——说明这些代码在知识库里完全没有记录，需要新增而非修改。"
    );
  }
  parts.push("可执行：读上述产物 + 对应源码，用 kb_write_card / kb_write_wiki 更新结论与 source_files。");
  return parts.join("");
}

// 有缺口：代码没变，但有源码从未被任何产物引用。
// 这是「知识库里没有、但项目代码有」的那一半，也是 agent 最容易忽略的一半——
// 因为没有任何「变更」事件提醒它，只能靠覆盖率信号。
function gapHint(d) {
  const dirs = d.uncoveredDirs || [];
  if (dirs.length === 0) return "";
  const list = dirs.slice(0, 8)
    .map((x) => `${x.dir}/（${x.count} 个未覆盖${x.samples.length ? `，如 ${x.samples.join(", ")}` : ""}）`)
    .join("；");
  return (
    `【知识库有缺口】以下源码未被任何知识产物引用（当前源码覆盖率 ${d.coverage}），`
    + `即知识库里没有它们的任何记录：${list}${dirs.length > 8 ? ` 等 ${dirs.length} 个目录` : ""}。`
    + "这不代表项目没有相关知识，只代表系统没建立映射——但这些文件确实缺卡片。"
    + "可执行：读源码后按目录补卡（kb_write_card），模块归属参考每个目录给出的 suggestedModule。"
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
