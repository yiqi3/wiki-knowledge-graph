//go:build !windows

package config

import "os"

func privateConfig(_ *os.File, info os.FileInfo) bool {
	return info.Mode().Perm() == 0o600
}
