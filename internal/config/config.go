// Package config 是唯一配置来源：读取 YAML 配置，未设置的项用默认值。
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"

	"repo-wiki/internal/security"
)

// Config 是 repo-wiki 的运行配置。
type Config struct {
	DataDir            string       `yaml:"data_dir"`
	AuthToken          string       `yaml:"auth_token"`
	AdminToken         string       `yaml:"admin_token"`
	LogLevel           string       `yaml:"log_level"`
	TaskTimeoutSeconds int          `yaml:"task_timeout_seconds"`
	MaxConcurrency     int          `yaml:"max_concurrency"`
	MaxRequestBytes    int64        `yaml:"max_request_bytes"`
	MaxItems           int          `yaml:"max_items"`
	TokenBudget        int          `yaml:"token_budget"`
	MaxItemTokens      int          `yaml:"max_item_tokens"`
	Scan               ScanConfig   `yaml:"scan"`
	Retrieval          SearchConfig `yaml:"retrieval"`
}

// ScanConfig 是索引扫描参数。
type ScanConfig struct {
	ExtraIgnoreDirs []string `yaml:"extra_ignore_dirs"`
	MaxFileBytes    int64    `yaml:"max_file_bytes"`
}

// SearchConfig 是检索最低分参数。
type SearchConfig struct {
	MinScore  float64 `yaml:"min_score"`
	AIRewrite bool    `yaml:"ai_rewrite"`
}

// data_dir 只保存全局注册表、日志与钩子配置；默认目录相对启动目录，切换目录时应显式指定同一份配置。
func Default() Config {
	return Config{
		DataDir:        ".repo-wiki-data",
		LogLevel:       "info",
		MaxConcurrency: 4, TaskTimeoutSeconds: 300,
		MaxRequestBytes: 1 << 20,
		MaxItems:        5,
		TokenBudget:     2000,
		MaxItemTokens:   1200,
		Scan:            ScanConfig{MaxFileBytes: security.MaxSourceBytes},
		Retrieval:       SearchConfig{MinScore: 0.15},
	}
}

// Load 读取配置文件并与默认值合并；配置文件不存在时返回默认配置。
// 配置包含访问凭据，文件权限过宽（组/其他用户可读）时拒绝加载。
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("读取配置文件失败: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !privateConfig(file, info) {
		return cfg, errors.New("配置文件权限过宽，须设置为仅运行账号可读写")
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return cfg, fmt.Errorf("读取配置文件失败: %w", err)
	}
	data, err = dropLegacyFields(data)
	if err != nil {
		return cfg, fmt.Errorf("解析配置文件失败: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("解析配置文件失败: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Validate 校验关键参数范围，避免 0 值导致静默兜底。
func (c Config) Validate() error {
	switch strings.ToLower(c.LogLevel) {
	case "", "debug", "info", "warn", "error":
	default:
		return errors.New("log_level 必须为 debug、info、warn 或 error")
	}
	if c.DataDir == "" {
		return errors.New("data_dir 不能为空")
	}
	if c.TaskTimeoutSeconds < 1 || c.TaskTimeoutSeconds > 86400 {
		return errors.New("task_timeout_seconds 必须在 1 到 86400 之间")
	}
	if c.MaxConcurrency < 1 {
		return errors.New("max_concurrency 必须大于 0")
	}
	if c.MaxItems < 1 || c.MaxItems > 20 {
		return errors.New("max_items 必须在 1 到 20 之间")
	}
	if c.TokenBudget < 1000 {
		return errors.New("token_budget 不能小于 1000")
	}
	if c.MaxItemTokens < 1 {
		return errors.New("max_item_tokens 必须大于 0")
	}
	return nil
}
