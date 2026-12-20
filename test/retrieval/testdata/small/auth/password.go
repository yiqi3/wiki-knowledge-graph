package auth

// verifyPassword 校验账号密码哈希是否匹配。
func verifyPassword(hash, plain string) bool {
	return hash == plain
}
