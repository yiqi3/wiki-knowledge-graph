---
kind: card
name: Web UI 挂载与取数口径
category: 模块架构
scope: ["wiki-web.js", "lib/web/**"]
source_files: ["wiki-web.js", "lib/web/data.mjs", "lib/web/render.mjs", "lib/web/page-js.mjs", "lib/web/style.mjs"]
---

## 四层职责，别混

- **wiki-web.js** 只做「取数 → 组装 → 写响应」与路由挂载
- **lib/web/data.mjs** 取数（统计 / 图谱 / 文件清单，node:sqlite 直读 db）
- **lib/web/render.mjs** 组装 HTML，纯函数：不读文件、不碰 db，喂一份假数据就能断言输出
- **lib/web/page-js.mjs / style.mjs** 浏览器端脚本与内联样式

不依赖外部前端框架，CSS/JS 全部内联，无 CDN、无字体外链。

## 挂载必须 removeAllListeners 再装分派器

把 GET / 的处理插到 MCP 的 request 监听之前，其余请求（含 POST /mcp）原样放行。

**为什么不能保留原监听器再让异步渲染先 await**：原监听器会在渲染完成前抢先写响应，await 回来后再写就触发 ERR_HTTP_HEADERS_SENT。所以必须先 removeAllListeners，再装一个同步分派器——GET / 走异步渲染（此时没有后续监听器抢答，可安全 await），其余请求同步转交给原监听器。MCP endpoint 的行为因此完全不变。

双端口模式下 Web server 没有 MCP handler，要有 404 兜底，否则未匹配请求会挂住。

## 数字口径必须与 kb_stats 一致

同一个仓库在 Web 页和 kb_stats 里看到的数字不能互相打脸。所以「源码文件集」与「产物→源码映射」不在 data.mjs 另写一份，直接复用 lib/products.mjs（kb_check_changes / kb_cleanup 用的是同一份实现）。

有一处刻意的例外：覆盖率分母放开 wiki/（其它忽略目录照旧）。这是拆分前 wiki-web.js 的既有行为，保持一致以免覆盖率数字跳变。**放开的是「wiki 不忽略」，不是「什么都扫」**。

索引库不存在时统计静默为 0，不让 Web UI 因为没建索引就整页失败——展示层不该比数据层更脆。

## 图谱大图要截断

节点超过 200 个时只保留连接度最高的节点，边只保留两端都保留的。连接度 = 节点出现在边两端的次数。不做截断，SVG 渲染会直接卡住。

前端按 kind 分组画同心圆环（file 最外环、function 最内环），文件节点超过 40 个时省略文字只画圆点，避免标签互相重叠。图谱数据内联为 JSON 时要把 < 转义成 \u003c，防止 </script> 提前闭合。
