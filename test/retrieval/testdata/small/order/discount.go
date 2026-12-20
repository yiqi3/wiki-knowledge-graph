package order

// discount 计算满减折扣：订单满 100 元减 20 元。
func discount(total int) int {
	if total >= 100 {
		return 20
	}
	return 0
}
