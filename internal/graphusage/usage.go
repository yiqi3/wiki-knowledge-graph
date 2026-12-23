// graphusage 记录图谱工具的成功调用，供提交前检查核验是否查过影响面。
package graphusage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"repo-wiki/internal/security"
)

// Entry 是一次图谱查询的摘要；只记录工具名、动作、节点名与命中状态。
type Entry struct {
	Time      int64    `json:"time"`
	ProjectID string   `json:"project_id"`
	Tool      string   `json:"tool"`
	Action    string   `json:"action"`
	Node      string   `json:"node,omitempty"`
	Hit       bool     `json:"hit,omitempty"`
	Files     []string `json:"files,omitempty"`
}

// Record 把一次查询追加到 .git/repo-wiki/graph-usage.jsonl；失败静默，不影响工具结果。
func Record(repoRoot, projectID, tool, action, node string, hit bool, files []string) {
	layout, err := security.InspectRepoRoot(repoRoot)
	if err != nil {
		return
	}
	dir := filepath.Join(layout.CommonDir, "repo-wiki")
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	line, err := json.Marshal(Entry{Time: time.Now().Unix(), ProjectID: projectID, Tool: tool, Action: action, Node: node, Hit: hit, Files: files})
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "graph-usage.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(line, '\n'))
}

// Read 读取证据文件；不存在或损坏的行忽略。
func Read(repoRoot string) []Entry {
	layout, err := security.InspectRepoRoot(repoRoot)
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(layout.CommonDir, "repo-wiki", "graph-usage.jsonl"))
	if err != nil {
		return nil
	}
	var out []Entry
	for _, line := range splitLines(data) {
		var e Entry
		if json.Unmarshal(line, &e) == nil {
			out = append(out, e)
		}
	}
	return out
}

func splitLines(data []byte) [][]byte {
	var out [][]byte
	start := 0
	for i, b := range data {
		if b == '\n' {
			if i > start {
				out = append(out, data[start:i])
			}
			start = i + 1
		}
	}
	if start < len(data) {
		out = append(out, data[start:])
	}
	return out
}
