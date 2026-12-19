// lib/concurrency.mjs —— 有上限的并发执行（文件系统批量操作专用）
// 必须限流：Promise.all 会一次性打开全部文件，上万文件直接撞 EMFILE 甚至 OOM。
// 不引 p-limit：本函数 20 行，新增依赖违反本地化判定。
// 调用点：snapshot 的 stat / hash 与 changes 的补 hash（同一逻辑第 3 处才提取）。
import path from "node:path";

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

// 重活闸门：同一项目同一时刻只准一个重建活（索引刷新/建图）在跑。
// 大项目里多个工具调用会同时触发刷新，不排队就会叠在一起把事件循环和内存压满。
// 后来的调用等待前一个结束而不是被拒绝——顺序执行不会丢活，只是慢一点。
function createSingleGate() {
  let tail = Promise.resolve();
  return async (work) => {
    const run = tail.then(work, work);
    // 失败也要让出队：否则前一个任务抛错会堵死后面所有人的等待链
    tail = run.then(() => {}, () => {});
    return run;
  };
}

// 同一根目录共用一个闸门；不同项目互不阻塞
const gates = new Map();
export function heavyGate(targetPath) {
  const key = path.resolve(targetPath);
  if (!gates.has(key)) gates.set(key, createSingleGate());
  return gates.get(key);
}

// 文件系统批量操作的默认并发数。
// 64 路在实测里与 32 路差别很小（43ms vs 49ms），但对机械硬盘和
// 远端文件系统更容易触发排队恶化，取 32 作折中。
export const FS_CONCURRENCY = 32;
