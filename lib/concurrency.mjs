// lib/concurrency.mjs —— 有上限的并发执行（文件系统批量操作专用）
//
// 为什么需要：快照与索引要对成百上千个文件各做一次 stat / readFile。
// 串行 await 时每次都是一轮事件循环往返，实测 api.yiqion.cn（1566 个源码文件）
// 串行 stat 462ms，32 路并发只要 58ms——同一件事，慢在排队而不在磁盘。
//
// 为什么不用 Promise.all(items.map(...))：那会把全部文件同时打开，
// 上万个文件直接撞 EMFILE（打开文件数上限）并可能触发 OOM。
// 必须限流。
//
// 为什么不引 p-limit 之类的包：本函数只有 20 行，而新增依赖要联网安装
// （违反 file-organization/reuse-and-deps.md 的本地化判定）。
//
// 调用点（同一逻辑出现 3 处才提取，这里是第 3 处）：
//   lib/snapshot.mjs  buildSnapshot（stat）/ hashAll（读文件算 hash）
//   lib/tools/changes.mjs  hashAdded（给新增文件补 hash）
export async function mapPool(items, limit, fn) {
  const list = items || [];
  if (list.length === 0) return [];
  // 并发数不得超过任务数，否则空转 worker
  const n = Math.max(1, Math.min(limit, list.length));
  const out = new Array(list.length);
  let next = 0;
  // 每个 worker 抢下一个未处理的索引：谁先空谁继续拿，
  // 不预先切分数组——切分会让快文件等慢文件，尾部出现长空转。
  const workers = Array.from({ length: n }, async () => {
    while (true) {
      const i = next++;
      if (i >= list.length) return;
      out[i] = await fn(list[i], i);
    }
  });
  await Promise.all(workers);
  return out;
}

// 文件系统批量操作的默认并发数。
// 64 路在实测里与 32 路差别很小（43ms vs 49ms），但对机械硬盘和
// 远端文件系统更容易触发排队恶化，取 32 作折中。
export const FS_CONCURRENCY = 32;
