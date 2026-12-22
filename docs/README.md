# Repo Wiki 2.0 文档索引

本目录汇集 Repo Wiki 2.0 的设计、质量、验收与配置文档。入口说明见根目录 [README.md](../README.md)。

## 设计文档

- [设计原文 REPO-WIKI-2.0.md](architecture/REPO-WIKI-2.0.md)：完整设计说明。
- [按议题拆分版](architecture/REPO-WIKI-2.0/README.md)：按议题拆分的归档版本，含实现状态表；正文原样取自原文，有出入以原文为准。
  - [00 · 项目定位与技术选型](architecture/REPO-WIKI-2.0/00-项目定位与技术选型.md)
  - [01 · 检索系统](architecture/REPO-WIKI-2.0/01-检索系统.md)
  - [02 · 任务上下文引擎](architecture/REPO-WIKI-2.0/02-任务上下文引擎.md)
  - [03 · 知识图谱](architecture/REPO-WIKI-2.0/03-知识图谱.md)
  - [04 · 知识生命周期与 AI 协作](architecture/REPO-WIKI-2.0/04-知识生命周期与AI协作.md)
  - [05 · 多仓库隔离](architecture/REPO-WIKI-2.0/05-多仓库隔离.md)
  - [06 · MCP 工具与 Skill](architecture/REPO-WIKI-2.0/06-MCP工具与Skill.md)
  - [07 · 知识产物与增量性能](architecture/REPO-WIKI-2.0/07-知识产物与增量性能.md)
  - [08 · 部署兼容与检索质量](architecture/REPO-WIKI-2.0/08-部署兼容与检索质量.md)
  - [09 · 迁移方案与验收](architecture/REPO-WIKI-2.0/09-迁移方案与验收.md)
  - [10 · 有向图谱与模型调度](architecture/REPO-WIKI-2.0/10-有向图谱与模型调度.md)
- [Wiki 文档导出与可选 AI 编写层建议](proposals/Wiki文档导出与可选AI编写层建议.md)：提案归档。

## 质量与评测

- [检索质量评估](quality/检索质量评估.md)：35 题指标、局限与复现方法。
- [真实项目检索](quality/真实项目检索.md)：四个真实项目的 92 题与 24 条调用链，以及 holdout 复测。
- [检索基线对比表](quality/检索基线对比表.md)：每个指标对应什么功能、当前值与门槛、是否达标。
- [语义评测](quality/语义评测.md)：主集、留出集与诊断集的判定口径。

## 验收记录

- [双平台验收记录](verification/platforms.md)
- [身份与隔离](verification/identity.md)、[多仓库隔离](verification/isolation.md)
- [重建验收](verification/rebuild.md)、[检索质量验收](verification/quality.md)
- [编码 AI 实测](verification/encoding-ai.md)、[并发生成与边界复核](verification/parallel-audit.md)

## 配置与规范

- [关键参数登记](关键参数登记.md)
- 构建与运行说明见根目录 [README.md](../README.md)

## 相关文件

- [许可证 LICENSE](../LICENSE)：AGPL-3.0。
- [AI 使用声明 AI-TRAINING.md](../AI-TRAINING.md)
- [robots.txt](../robots.txt)、[ai.txt](../ai.txt)
