package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"repo-wiki/internal/storage"
	"strings"
)

func runWiki(ctx context.Context, args []string, out, diag io.Writer) error {
	if len(args) > 0 && (args[0] == "plan" || args[0] == "build" || args[0] == "check") {
		return runBook(ctx, args[0], args[1:], out, diag)
	}
	fs := newFlagSet("wiki", diag)
	var c commonFlags
	addCommonFlags(fs, &c)
	node := fs.String("node", "", "符号名或 ID")
	mode := fs.String("mode", "impact", "impact 或 deps")
	depth := fs.Int("depth", 2, "查询层数")
	ai := fs.Bool("ai", false, "向配置的模型发送符号调用对生成待验证草稿")
	raw := fs.Bool("json", false, "导出图谱 JSON")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if strings.TrimSpace(*node) == "" || *depth < 1 || *depth > 5 || (*mode != "impact" && *mode != "deps") || (*ai && *raw) {
		return errors.New("请指定节点、方向和 1–5 层深度，AI 仅支持 Markdown")
	}
	cfg, err := c.load()
	if err != nil {
		return err
	}
	reg, err := openRegistry(cfg)
	if err != nil {
		return errors.New("无法打开项目目录")
	}
	defer reg.Close()
	p, err := resolveProject(reg, c.project, c.repo)
	if err != nil {
		return errors.New("请指定已扫描的工作区")
	}
	_, s, err := storage.OpenWorkspace(cfg.DataDir, p.ProjectID, p.WorkspaceID)
	if err != nil {
		return errors.New("无法打开工作区")
	}
	defer s.Close()
	g, err := s.WithContext(ctx).Calls(*node, *mode, *depth, true)
	if err != nil {
		return errors.New("图谱查询失败")
	}
	if len(g.Nodes) == 0 {
		return errors.New("未命中节点，请检查扫描状态和符号名")
	}
	if *raw {
		return printJSON(out, g)
	}
	return writeWiki(ctx, g, *mode, *ai, out, diag)
}

func writeWiki(ctx context.Context, g storage.CallGraph, mode string, ai bool, out, diag io.Writer) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# 静态调用图 · %s\n\n", mode)
	names := map[string]string{}
	ids := map[string]int{}
	for i, n := range g.Nodes {
		names[n.ID] = n.Name
		ids[n.ID] = i + 1
		fmt.Fprintf(&b, "- N%d · %d 跳 · %s · %s:%d\n", i+1, g.Hops[n.ID], literal(n.Name), literal(n.Path), n.StartLine)
	}
	if len(g.Edges) == 0 {
		b.WriteString("\n没有可确认的静态调用。\n")
	}
	labels := map[string]string{"closure": "闭包内", "go": "异步", "defer": "延迟"}
	var pairs [][2]string
	for i, e := range g.Edges {
		tag := ""
		if label := labels[e.CallMode]; label != "" {
			tag = "（" + label + "）"
		}
		fmt.Fprintf(&b, "\n- E%d · N%d%s → N%d · %s:%d\n", i+1, ids[e.Src], tag, ids[e.Dst], literal(e.SourcePath), e.StartLine)
		pairs = append(pairs, [2]string{names[e.Src] + tag, names[e.Dst]})
	}
	if len(pairs) > 0 && len(pairs) <= 60 {
		b.WriteString("\n~~~mermaid\nflowchart LR\n")
		for _, e := range g.Edges {
			arrow := "-->"
			if label := labels[e.CallMode]; label != "" {
				arrow += "|" + label + "|"
			}
			fmt.Fprintf(&b, "N%d %s N%d\n", ids[e.Src], arrow, ids[e.Dst])
		}
		b.WriteString("~~~\n")
	}
	if ai && len(pairs) > 0 {
		draft, ok := dispatchDraft(ctx, pairs)
		if ok {
			fmt.Fprintf(&b, "\n## AI 草稿（待验证）\n\n%s\n", literal(draft))
		} else {
			fmt.Fprintln(diag, "AI 草稿不可用，仅输出本地静态证据")
		}
	}
	_, err := io.WriteString(out, b.String())
	return err
}

func literal(s string) string {
	return strings.Repeat("\x60", 2) + " " + strings.Join(strings.Fields(strings.ReplaceAll(s, "\x60", "｀")), " ") + " " + strings.Repeat("\x60", 2)
}
