//go:build !windows

package config

import "os"

// tightenConfigUnix 把配置文件收紧为仅属主读写。
func tightenConfigUnix(path string) error {
	return os.Chmod(path, 0o600)
}

func init() {
	tightenConfigPermissions = tightenConfigUnix
}
