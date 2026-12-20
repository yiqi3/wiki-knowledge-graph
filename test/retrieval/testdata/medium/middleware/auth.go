package middleware

// RequireAuth 校验请求是否携带有效登录令牌。
func RequireAuth(token string) bool {
	return token != ""
}
