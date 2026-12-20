// Package config 的首次启动引导：生成配置文件与访问令牌。
package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

// GenerateToken 生成 32 字节随机令牌，返回 43 字符的无填充 base64url。
func GenerateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("生成随机令牌失败: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// Ensure 确保配置文件存在且带齐访问令牌，返回配置与是否新建文件。
func Ensure(path string) (Config, bool, error) {
	if path == "" {
		return Config{}, false, errors.New("必须提供配置路径")
	}
	created := false
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		created = true
	} else if err != nil {
		return Config{}, false, fmt.Errorf("检查配置文件失败: %w", err)
	}
	cfg, err := Load(path)
	if err != nil {
		return Config{}, false, err
	}
	if cfg.AuthToken != "" && cfg.AdminToken != "" {
		return cfg, created, nil
	}
	if err := fillTokens(&cfg); err != nil {
		return Config{}, false, err
	}
	if err := writeConfigAtomic(path, cfg); err != nil {
		return Config{}, false, err
	}
	return cfg, created, nil
}

// fillTokens 只为为空的令牌生成新值，已有令牌保持不变。
func fillTokens(cfg *Config) error {
	for _, token := range []*string{&cfg.AuthToken, &cfg.AdminToken} {
		if *token != "" {
			continue
		}
		value, err := GenerateToken()
		if err != nil {
			return err
		}
		*token = value
	}
	return nil
}

// writeConfigAtomic 先写同目录临时文件并收紧权限、校验，再原子替换目标文件。
func writeConfigAtomic(path string, cfg Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".repo-wiki-config-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时配置文件失败: %w", err)
	}
	tmpName := tmp.Name()
	// 失败时清理临时文件；改名为目标文件后清理不会命中。
	defer func() {
		tmp.Close()
		os.Remove(tmpName)
	}()
	if err := callTightenConfigPermissions(tmpName); err != nil {
		return fmt.Errorf("收紧配置文件权限失败: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}
	if _, err := Load(tmpName); err != nil {
		return fmt.Errorf("新配置校验失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("替换配置文件失败: %w", err)
	}
	return nil
}
