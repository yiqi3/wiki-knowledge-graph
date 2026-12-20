package order

// CalcTotal 计算订单总金额并应用满减折扣。
func CalcTotal(total int) int {
	return total - discount(total)
}
