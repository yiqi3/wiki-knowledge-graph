package util

// ToCents 把元金额转换为分。
func ToCents(yuan int) int {
	return yuan * 100
}

// FromCents 把分金额转换回元。
func FromCents(cents int) int {
	return cents / 100
}
