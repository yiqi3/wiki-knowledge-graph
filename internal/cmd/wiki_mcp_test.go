package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	wiki "repo-wiki/internal/wikiexport"
	"strings"
	"testing"
)

func TestMCPEvidenceIsolation(t *testing.T) {
	d := new(dispatcher)
	for i := range 12 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			name := fmt.Sprintf("Entry_%d", i)
			scope := evidenceScope{prompt: wiki.Prompt{Symbols: []string{name}}}
			data, ok := d.readEvidence(t.Context(), scope)
			var got wiki.Prompt
			if !ok || json.Unmarshal(data, &got) != nil || len(got.Symbols) != 1 || got.Symbols[0] != name {
				t.Fatal("MCP 任务隔离失败")
			}
		})
	}
	t.Cleanup(func() {
		if d.stats.MCPReads != 12 {
			t.Fatal(d.stats)
		}
	})
}
func TestMCPEvidenceRejectsMissingOrCanceled(t *testing.T) {
	d := new(dispatcher)
	for _, scope := range []evidenceScope{{}, {peer: true}, {pairs: make([][2]string, 61)}, {prompt: wiki.Prompt{Symbols: []string{strings.Repeat("a", 33000)}}}} {
		if _, ok := d.readEvidence(t.Context(), scope); ok {
			t.Fatal("未授权的证据")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, ok := d.readEvidence(ctx, evidenceScope{pairs: [][2]string{{"A", "B"}}}); ok || d.stats.MCPReads != 0 {
		t.Fatal("取消后仍可读取")
	}
}
