package auth

// Login 校验账号密码并创建登录会话。
func Login(user, pass string) bool {
	return verifyPassword(user, pass)
}
