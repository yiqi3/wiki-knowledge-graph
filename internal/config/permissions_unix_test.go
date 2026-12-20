//go:build !windows

package config

import (
	"os"
	"testing"
)

func setConfigPermissions(t *testing.T, path string, private bool) {
	t.Helper()
	mode := os.FileMode(0o600)
	if !private {
		mode = 0o644
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}
