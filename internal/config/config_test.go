package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileReturnsDefault(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "absent.yaml"))
	if err != nil {
		t.Fatalf("缺失文件应回退默认值: %v", err)
	}
	if cfg.MaxItems != 5 || cfg.TokenBudget != 2000 {
		t.Fatalf("默认值不对: %+v", cfg)
	}
}

func TestLoadRejectsLoosePermissions(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	writeConfig(t, p, "data_dir: /tmp/x\n", false)
	if _, err := Load(p); err == nil {
		t.Fatal("权限过宽的配置必须拒绝")
	}
}

func TestLoadRejectsUnknownField(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	writeConfig(t, p, "data_dir: /tmp/x\nunknown_key: 1\n", true)
	if _, err := Load(p); err == nil {
		t.Fatal("未知字段必须报错")
	}
}

func TestLoadParsesValues(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	content := "data_dir: /tmp/rw-data\nhttp_addr: 127.0.0.1:21999\nmax_items: 8\ntoken_budget: 3000\n"
	writeConfig(t, p, content, true)
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DataDir != "/tmp/rw-data" || cfg.HTTPAddr != "127.0.0.1:21999" || cfg.MaxItems != 8 || cfg.TokenBudget != 3000 {
		t.Fatalf("解析结果不对: %+v", cfg)
	}
	if cfg.MaxConcurrency != 4 {
		t.Fatalf("未设置的项必须保留默认值: %+v", cfg)
	}
}

func writeConfig(t *testing.T, path, body string, private bool) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	setConfigPermissions(t, path, private)
}
