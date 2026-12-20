package config

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestGenerateToken(t *testing.T) {
	first, err := GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	second, err := GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 43 || len(second) != 43 {
		t.Fatalf("令牌长度应为 43: %d %d", len(first), len(second))
	}
	if first == second {
		t.Fatal("两次生成的令牌不能相同")
	}
	raw, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil || len(raw) != 32 {
		t.Fatalf("令牌必须是 32 字节无填充 base64url: %v", err)
	}
}

func TestEnsureCreatesConfigWithTokens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg, created, err := Ensure(path)
	if err != nil {
		t.Fatalf("首次启动应生成配置: %v", err)
	}
	if !created {
		t.Fatal("首次调用必须返回 created=true")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("配置文件必须存在: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("配置文件权限必须为 0600: %o", info.Mode().Perm())
	}
	if len(cfg.AuthToken) != 43 || len(cfg.AdminToken) != 43 {
		t.Fatalf("令牌长度不对: auth=%d admin=%d", len(cfg.AuthToken), len(cfg.AdminToken))
	}
	if cfg.AuthToken == cfg.AdminToken {
		t.Fatal("AuthToken 与 AdminToken 不能相同")
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("生成的配置必须能通过 Load: %v", err)
	}
	if loaded.DataDir != cfg.DataDir || loaded.HTTPAddr != cfg.HTTPAddr ||
		loaded.AuthToken != cfg.AuthToken || loaded.AdminToken != cfg.AdminToken {
		t.Fatalf("写出的配置与返回不一致: %+v 对比 %+v", loaded, cfg)
	}
	again, created, err := Ensure(path)
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("二次调用不能重复创建")
	}
	if again.AuthToken != cfg.AuthToken || again.AdminToken != cfg.AdminToken {
		t.Fatal("二次调用不能改变令牌")
	}
}

func TestEnsureFillsMissingTokens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := "data_dir: /tmp/rw-custom\nhttp_addr: 127.0.0.1:21999\nauth_token: keep-me\n"
	writeConfig(t, path, body, true)
	cfg, created, err := Ensure(path)
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("已有文件不能报新建")
	}
	if cfg.DataDir != "/tmp/rw-custom" || cfg.HTTPAddr != "127.0.0.1:21999" {
		t.Fatalf("已有配置被改动: %+v", cfg)
	}
	if cfg.AuthToken != "keep-me" {
		t.Fatalf("已有 auth_token 必须保留: %q", cfg.AuthToken)
	}
	if len(cfg.AdminToken) != 43 {
		t.Fatalf("admin_token 必须补齐: %q", cfg.AdminToken)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.DataDir != "/tmp/rw-custom" || loaded.HTTPAddr != "127.0.0.1:21999" ||
		loaded.AuthToken != "keep-me" || loaded.AdminToken != cfg.AdminToken {
		t.Fatalf("补写结果未保留或未落盘: %+v", loaded)
	}
}

func TestEnsureRejectsLoosePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := "data_dir: /tmp/rw-custom\n"
	writeConfig(t, path, body, false)
	if _, _, err := Ensure(path); err == nil {
		t.Fatal("权限过宽的配置必须拒绝")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != body {
		t.Fatalf("拒绝时不能修改原文件: %q", data)
	}
}

func TestEnsureRejectsEmptyPath(t *testing.T) {
	if _, _, err := Ensure(""); err == nil {
		t.Fatal("空路径必须报错")
	}
}
