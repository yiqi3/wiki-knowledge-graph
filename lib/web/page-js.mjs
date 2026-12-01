// lib/web/page-js.mjs —— 图谱页的前端脚本（浏览器端执行，原生 JS 无框架）
//
// 为什么单独成文件：这段是约 90 行的浏览器脚本，属于前端职责，与「服务端取数」
// 和「HTML 组装」都不相干；留在渲染文件里会把后者顶到行数死线之上。
// 用函数返回字符串而不是常量：渲染时求值，便于将来按需拼入运行期参数。
export function pageJs() {
  return `
(function () {
  var DATA = window.__WIKI_DATA__ || { nodes: [], edges: [], truncated: 0 };
  var svg = document.getElementById("graph");
  var detail = document.getElementById("detail");
  // 类型 → 颜色 / 布局半径（file 最外环，function 最内环）
  var KIND_COLOR = { file: "#64748b", class: "#2563eb", interface: "#7c3aed", function: "#059669" };
  var KIND_R = { file: 295, class: 220, interface: 155, function: 100 };
  var EDGE_COLOR = { import: "#93c5fd", extends: "#86efac", implements: "#fcd34d", uses: "#cbd5e1" };
  var CX = 500, CY = 330;
  var nodeById = {};
  DATA.nodes.forEach(function (n) { nodeById[n.id] = n; });

  // —— 布局：每种 kind 一组同心圆环，环内按角度均匀分布 ——
  function layout(nodes) {
    var byKind = {};
    nodes.forEach(function (n) { (byKind[n.kind] = byKind[n.kind] || []).push(n); });
    var pos = {};
    Object.keys(byKind).forEach(function (kind) {
      var list = byKind[kind];
      var R = KIND_R[kind] !== undefined ? KIND_R[kind] : 250;
      list.forEach(function (n, i) {
        var a = (i / list.length) * Math.PI * 2 - Math.PI / 2; // 从正上方顺时针均分
        pos[n.id] = { x: CX + R * Math.cos(a), y: CY + R * Math.sin(a) };
      });
    });
    return pos;
  }

  // —— 绘制 SVG（先边后节点，点击详情用事件委托） ——
  function render() {
    var nodes = DATA.nodes;
    var keep = {};
    nodes.forEach(function (n) { keep[n.id] = 1; });
    var edges = DATA.edges.filter(function (e) { return keep[e.src] && keep[e.dst]; });
    var pos = layout(nodes);
    var parts = [];
    // 边：线段 + 按类型着色
    edges.forEach(function (e) {
      var p1 = pos[e.src], p2 = pos[e.dst];
      if (!p1 || !p2) return;
      parts.push('<line class="edge" data-type="' + e.type + '" x1="' + p1.x + '" y1="' + p1.y +
        '" x2="' + p2.x + '" y2="' + p2.y + '" stroke="' + (EDGE_COLOR[e.type] || "#cbd5e1") + '" stroke-width="1.2"/>');
    });
    // 文件节点过多时省略文字，仅画圆点（避免标签互相重叠）
    var fileCount = (byKindCount(nodes)["file"] || 0);
    var hideFileText = fileCount > 40;
    // 节点：圆点 + 名字（超长截断）
    nodes.forEach(function (n) {
      var p = pos[n.id];
      if (!p) return;
      var r = (n.kind === "class" || n.kind === "interface") ? 7 : (n.kind === "function" ? 5.5 : 4);
      var showText = !(n.kind === "file" && hideFileText);
      var label = showText ? (n.name.length > 14 ? n.name.slice(0, 13) + "…" : n.name) : "";
      parts.push('<g class="node" data-id="' + n.id + '" transform="translate(' + p.x + ',' + p.y + ')">' +
        '<circle r="' + r + '" fill="' + (KIND_COLOR[n.kind] || "#94a3b8") + '"/>' +
        (label ? '<text y="' + (r + 12) + '" text-anchor="middle" class="nlabel">' + label + "</text>" : "") +
        "</g>");
    });
    svg.innerHTML = parts.join("");
    // 截断提示
    if (DATA.truncated > 0) {
      detail.textContent = "节点数超过 " + DATA.nodes.length + " 上限，已按连接度保留前 " + nodes.length + " 个（截断 " + DATA.truncated + "）。";
    }
  }

  function byKindCount(nodes) {
    var c = {};
    nodes.forEach(function (n) { c[n.kind] = (c[n.kind] || 0) + 1; });
    return c;
  }

  // —— 点击节点/边：在详情栏显示 file/line/kind 及关联关系 ——
  var edgeList = DATA.edges.map(function (e) {
    return { type: e.type, src: e.src, dst: e.dst, from: nodeById[e.src], to: nodeById[e.dst] };
  });
  svg.addEventListener("click", function (ev) {
    var g = ev.target && ev.target.closest ? ev.target.closest(".node") : null;
    if (!g) { if (!DATA.truncated) detail.textContent = ""; return; }
    var id = Number(g.getAttribute("data-id"));
    var n = nodeById[id];
    if (!n) return;
    var rels = edgeList.filter(function (e) { return e.src === id || e.dst === id; });
    var html = "<b>" + n.kind + "</b> " + n.name + " <span class='dim'>@ " + n.file + ":" + n.line + "</span> — 关联 " + rels.length + " 条边";
    if (rels.length) {
      html += "<br>" + rels.slice(0, 24).map(function (e) {
        var other = e.src === id ? e.to : e.from;
        return "<span class='rel'>" + e.type + "</span> → " + (other ? other.name : "?");
      }).join("<br>");
      if (rels.length > 24) html += "<br>… 其余 " + (rels.length - 24) + " 条略";
    }
    detail.innerHTML = html;
  });
  render();
})();
`;
}
