// legacy_test 覆盖旧版配置字段的兼容读取。
package config

import (
	"path/filepath"
	"testing"
)

func TestLoadIgnoresLegacyFields(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	body := "data_dir: /tmp/rw-data\nhttp_addr: 0.0.0.0:21873\nauth_token: a\nadmin_token: b\nretrieval:\n  min_score: 0.2\n  weights:\n    body: 0.9\n"
	writeConfig(t, p, body, true)
	cfg, err := Load(p)
	if err != nil {
		t.Fatalf("旧版字段应被忽略而不是报错: %v", err)
	}
	if cfg.DataDir != "/tmp/rw-data" || cfg.Retrieval.MinScore != 0.2 {
		t.Fatalf("旧版配置的有效字段应保留: %+v", cfg)
	}
}

func TestLoadStillRejectsUnknownField(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	writeConfig(t, p, "data_dir: /tmp/rw-data\nstill_unknown: 1\n", true)
	if _, err := Load(p); err == nil {
		t.Fatal("未登记的未知字段仍必须报错")
	}
}
