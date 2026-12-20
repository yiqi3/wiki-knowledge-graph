// errors 定义本包的错误常量。
package mcp

import "errors"

// errNoToken 表示 HTTP 模式缺少访问凭据。
var errNoToken = errors.New("HTTP 模式必须配置 auth_token，禁止默认匿名访问")
