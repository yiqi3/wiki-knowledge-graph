// lib/web/style.mjs —— Web UI 的内联样式（页面只此一份，不依赖外部 CDN/字体）
// 单独成文件是因为它是纯样式常量：与渲染逻辑无关，改配色时不该翻渲染代码。
// 浅色主题，文字与背景保持高对比度（暗色块上只用浅色字，正文用 #1e293b）。
export const PAGE_CSS = `
  :root { color-scheme: light; }
  * { box-sizing: border-box; }
  body { margin: 0; font-family: "PingFang SC", "Microsoft YaHei", "Segoe UI", system-ui, sans-serif; background: #f1f5f9; color: #1e293b; }
  header { background: #0f172a; color: #f8fafc; padding: 20px 28px; }
  header h1 { margin: 0 0 4px; font-size: 22px; }
  header .sub { margin: 0 0 14px; font-size: 12px; color: #94a3b8; word-break: break-all; }
  .stats { display: flex; flex-wrap: wrap; gap: 12px; }
  .stat { background: #1e293b; border: 1px solid #334155; border-radius: 10px; padding: 10px 18px; min-width: 120px; }
  .stat-num { font-size: 24px; font-weight: 700; color: #38bdf8; }
  .stat-label { font-size: 12px; color: #cbd5e1; margin-top: 2px; }
  main { padding: 20px 28px; display: flex; flex-direction: column; gap: 20px; }
  .card { background: #fff; border: 1px solid #e2e8f0; border-radius: 12px; padding: 18px 20px; box-shadow: 0 1px 2px rgba(15,23,42,.05); }
  .card h2 { margin: 0 0 12px; font-size: 16px; }
  .hint { font-size: 12px; font-weight: 400; color: #64748b; margin-left: 8px; }
  .legend { display: flex; flex-wrap: wrap; gap: 14px; margin-bottom: 10px; font-size: 12px; color: #475569; }
  .legend .lg { display: inline-flex; align-items: center; gap: 5px; }
  .lg .dot { width: 10px; height: 10px; border-radius: 50%; display: inline-block; }
  .lg .line { width: 18px; height: 3px; display: inline-block; border-radius: 2px; }
  #graph-wrap { border: 1px solid #e2e8f0; border-radius: 10px; background: #fbfdff; overflow: hidden; }
  #graph { width: 100%; height: auto; display: block; }
  .nlabel { font-size: 10px; fill: #334155; pointer-events: none; }
  .node { cursor: pointer; }
  .node circle { stroke: #fff; stroke-width: 1.5; transition: stroke .15s; }
  .node:hover circle { stroke: #0f172a; stroke-width: 2.5; }
  .edge { opacity: .75; }
  #detail { margin-top: 10px; min-height: 22px; font-size: 13px; line-height: 1.7; color: #334155; }
  #detail .dim { color: #94a3b8; }
  #detail .rel { display: inline-block; background: #f1f5f9; border: 1px solid #e2e8f0; border-radius: 4px; padding: 0 6px; margin-right: 4px; font-size: 11px; color: #475569; }
  .empty { color: #94a3b8; font-size: 13px; padding: 8px 0; }
  .lists { display: grid; grid-template-columns: repeat(auto-fit, minmax(280px, 1fr)); gap: 18px; }
  .list-col h3 { margin: 0 0 8px; font-size: 13px; color: #475569; }
  .list-col ul { margin: 0; padding: 0; list-style: none; max-height: 340px; overflow-y: auto; border: 1px solid #e2e8f0; border-radius: 8px; }
  .list-col li { font-size: 12px; padding: 6px 10px; border-bottom: 1px solid #f1f5f9; word-break: break-all; }
  .list-col li:last-child { border-bottom: none; }
  .list-col li .tag { display: inline-block; font-size: 10px; color: #0f766e; background: #ccfbf1; border-radius: 3px; padding: 0 5px; margin-right: 6px; }
  footer { padding: 12px 28px 24px; font-size: 12px; color: #94a3b8; }
`;
