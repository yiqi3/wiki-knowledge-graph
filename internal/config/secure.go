package config

import "errors"

// tightenConfigPermissions 由各平台文件在 init 中注入实现。
var tightenConfigPermissions func(string) error

func callTightenConfigPermissions(path string) error {
	if tightenConfigPermissions == nil {
		return errors.New("当前平台缺少配置文件权限实现")
	}
	return tightenConfigPermissions(path)
}
