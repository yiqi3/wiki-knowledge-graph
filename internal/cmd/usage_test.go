package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"repo-wiki/internal/usage"
)

func TestUsageCommand(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("project", ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	call := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := Run(context.Background(), "usage", append([]string{"-repo", "project"}, args...), &out, io.Discard); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if !strings.Contains(call(), `"task_usage": null`) {
		t.Fatal("无样本不计算比例")
	}
	args := []string{"-action", "record", "-task-id", "unique-sample", "-used-context", "1", "-source-search", "0", "-gap-found", "0"}
	for _, want := range []bool{true, false} {
		var got struct {
			ProjectID string         `json:"project_id"`
			Inserted  bool           `json:"inserted"`
			Summary   *usage.Summary `json:"task_usage"`
		}
		if err := json.Unmarshal([]byte(call(args...)), &got); err != nil || got.ProjectID == "" || got.Inserted != want || got.Summary == nil || got.Summary.Total != 1 || got.Summary.ContextOnlyRate != 1 {
			t.Fatal(got, err)
		}
	}
	csv := call("-action", "export")
	if !strings.HasPrefix(csv, strings.Join(usage.Header(), ",")) || !strings.HasSuffix(csv, ",1,0,0\n") || strings.Contains(csv, "unique-sample") {
		t.Fatal(csv)
	}
	for _, invalid := range [][]string{args[:len(args)-2], {"-action", "stats", "-task-id", "x"}, {"-action", "unknown"}, {"-action", "export", "extra"}} {
		if err := Run(context.Background(), "usage", invalid, io.Discard, io.Discard); err == nil {
			t.Fatal(invalid)
		}
	}
	args[7] = "1"
	if err := Run(context.Background(), "usage", append([]string{"-repo", "project"}, args...), io.Discard, io.Discard); err == nil {
		t.Fatal("不能用相同标识覆盖旧值")
	}
}
