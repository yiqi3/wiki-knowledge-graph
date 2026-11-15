// paths.mjs —— 知识库目录布局的单一来源（所有模块共用，禁止各自再抄一份路径拼接）
//
// 布局（<repo> 为被索引的项目根，非本项目）：
//   <repo>/wiki/                         知识库根 = getRepowikiRoot
//   <repo>/wiki/<lang>/content/…         Repo Wiki 页面（zh / en）
//   <repo>/wiki/knowledge/<lang>/…       知识卡片（_index.yaml / _module.yaml 也在这一层）
//   <repo>/wiki/memory/PROJECT.md       项目级长期记忆
//   <repo>/wiki/<lang>/meta/            页面级元数据
//   <repo>/wiki/index/…                 派生索引（向量 / 图谱，已 gitignore）
//   <repo>/wiki/.meta/                  运行态（变更快照 / trash，已 gitignore）
//   $WIKI_MEMORY_DIR/GLOBAL.md           用户级长期记忆，默认 /root/wiki-memory（仓库外）
import path from "path";

// 知识库根：targetPath 下固定 wiki/
export function getRepowikiRoot(targetPath) {
  return path.join(targetPath, "wiki");
}

// 语言目录：wiki/<lang>/
export function getLangDir(targetPath, lang = "zh") {
  return path.join(getRepowikiRoot(targetPath), lang);
}

// Repo Wiki 页面目录：wiki/<lang>/content/
export function getContentDir(targetPath, lang = "zh") {
  return path.join(getLangDir(targetPath, lang), "content");
}

// 知识卡片目录：wiki/knowledge/<lang>/
export function getKnowledgeDir(targetPath, lang = "zh") {
  return path.join(getRepowikiRoot(targetPath), "knowledge", lang);
}

// 页面级元数据目录：wiki/<lang>/meta/
export function getMetaDir(targetPath, lang = "zh") {
  return path.join(getLangDir(targetPath, lang), "meta");
}

// 项目级长期记忆目录：wiki/memory/
export function getMemoryDir(targetPath) {
  return path.join(getRepowikiRoot(targetPath), "memory");
}

// 变更检测快照文件：wiki/.meta/file-snapshot.json
export function getSnapshotPath(targetPath) {
  return path.join(getRepowikiRoot(targetPath), ".meta", "file-snapshot.json");
}

// 用户级长期记忆目录（仓库外）：WIKI_MEMORY_DIR 或 /root/wiki-memory
// 注意：与 vector.js 的 GLOBAL_MEMORY_DIR 同源，两边都从本文件引，避免各写一份默认值走偏
export function getGlobalMemoryDir() {
  return process.env.WIKI_MEMORY_DIR || "/root/wiki-memory";
}
