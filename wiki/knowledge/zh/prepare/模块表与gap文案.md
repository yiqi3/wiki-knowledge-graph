---
kind: card
name: 模块表与 gap 文案
category: 业务逻辑
scope: ["lib/prepare/module-index.mjs", "lib/prepare/gap-hint.mjs", "lib/prepare/language-fallback.mjs"]
source_files: ["lib/prepare/module-index.mjs", "lib/prepare/gap-hint.mjs", "lib/prepare/language-fallback.mjs"]
---

## 模块表：_index.yaml 曾被写了却没人读

_index.yaml / _module.yaml 一直被「写入」和「计数」，却从未被任何读取路径消费。kb_prepare 的模块导航是它们的第一个消费者。接通时踩了两个坑，都是「看起来接通了，实际一条都没命中」：

**① scope 尾斜杠。** _index.yaml 里 12 个模块的 scope 全部以 "/" 结尾，而 globToRegExp("internal/config/") 对 internal/config/config.go 返回 false。不归一化 = 模块匹配 100% 静默失配。修法是把「目录前缀」写法补成 dir/**，而不是去改 globToRegExp 本身——它对真正的 glob 是对的。

**② 隐式模块。** 卡片目录里的「横切主题」有 6 张卡（含 3 张 HIGH），但不在 _index.yaml 的模块列表里。只认 _index.yaml 会漏掉全部 HIGH 层主体。所以模块集合 = _index.yaml 的模块 ∪ 卡片目录集合，后者标记 implicit。

还有一个二义性：无扩展名、无尾斜杠的 scope 既可能是根目录文件（Makefile）也可能是目录名。这里不用花括号展开（globToRegExp 不支持 {a,b}，实测对 Makefile 返回 false），而是给同一写法生成多个候选 glob 逐个试。

非法 glob 不抛错，当作不命中——模块表是辅助信息，不该让整个检索失败。

## gap 的 hint 是唯一的可执行出口

每条状态都必须给出「agent 下一步该做什么」，否则它只是噪音。所以文案与判定分开放：判定会随数据变化，文案会随产品措辞变化，混在一起两者互相拖累。

**措辞铁律（最容易被写歪的一处）：**

- mapping_missing → 必须含「不代表项目没有相关知识」，结论是「去读代码」
- not_found → 必须含「未找到」，结论是「换个说法 / 问用户」

两者绝不能混用，否则 agent 会把「系统没建映射」误读成「项目没有这方面知识」。

**not_initialized 与 index_unavailable 是两种完全不同的问题，修复指引相反。** 实测空目录与不存在的 targetPath 都曾报 index_unavailable 并建议「运行 kb_index」——但 kb_index 只索引源码、不产生知识卡片，用户照做会一直空转。知识库没建时该做的是建知识库，不是重建索引。

**预算提示必须指出真正卡住的那个约束。** 实测反例：提示说「提到 2136 可纳入某篇（1392t）」，但 1392 > maxItemTokens(1200)，照做后仍然进不来，而且返回同一句建议——用户提一次预算、失败、再提、再失败。三个约束（maxItems / maxItemTokens / maxTokens）各自独立，优先级是先看单篇是否就超了（硬墙），再看篇数，最后才是总量。

**指路必须指向真正含清单的字段。** 早期 hint 写「用 candidate_domains 重试」，但顶层 candidateDomains 只在「零候选」时才填充，实际案例里它是空数组，真正的领域清单在 gap.notCoveredDomains。指引指到空数组等于让人无从下手。

## 语言降级：判据只看卡片与页面，不能看记忆

记忆文件语言无关，任何语言下都会加载到它。用它判断会让「en 下只有记忆、没有任何卡片页面」被误判成「en 有知识」，于是返回空结果却不提示语言问题。

这段逻辑单独成文件的理由是它在阶段 0 就 return，后面的候选发现/预算/组装全都不执行。留在主函数里会让 prepare() 超过 50 行目标线，也让「什么情况下提前返回」难以一眼看清。降级路径同样要带 drift 提示——否则这条提前返回会让 agent 收不到任何该建库的信号。
