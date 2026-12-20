package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestIngestCommandDryRunAndApply(t *testing.T) {
	t.Chdir(t.TempDir())
	repo := filepath.Join("project")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	wiki := filepath.Join(t.TempDir(), "wiki")
	cardPath := filepath.Join(wiki, "knowledge", "zh", "m-1", "概述.md")
	if err := os.MkdirAll(filepath.Dir(cardPath), 0700); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: 计费模块概述\nkind: overview\nstatus: pending_verification\nbasis: 工作区文件摘要与静态分析\nsource_files:\n  - billing.go\n---\n\n## 计费\n\n计费模块正文。\n"
	if err := os.WriteFile(cardPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := Run(context.Background(), "ingest", args, &out, io.Discard); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	var preview struct {
		DryRun   bool `json:"dry_run"`
		Inserted int  `json:"inserted"`
	}
	if err := json.Unmarshal([]byte(run("-repo", repo, "-wiki", wiki)), &preview); err != nil || !preview.DryRun || preview.Inserted != 1 {
		t.Fatal(preview, err)
	}
	var applied struct {
		DryRun   bool `json:"dry_run"`
		Inserted int  `json:"inserted"`
	}
	if err := json.Unmarshal([]byte(run("-repo", repo, "-wiki", wiki, "-apply")), &applied); err != nil || applied.DryRun || applied.Inserted != 1 {
		t.Fatal(applied, err)
	}
	if err := Run(context.Background(), "ingest", []string{"-repo", repo}, io.Discard, io.Discard); err == nil {
		t.Fatal("缺少 -wiki 应报错")
	}
}
