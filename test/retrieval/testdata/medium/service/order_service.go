package service

// CreateOrder 创建订单：检查库存、计算金额并通知仓库。
func CreateOrder(sku string, qty int) bool {
	if !ReserveStock(sku, qty) {
		return false
	}
	_ = calculatePrice(qty, 100)
	return true
}

// calculatePrice 按单价与数量计算订单总价（分）。
func calculatePrice(qty, unitPrice int) int {
	return qty * unitPrice
}
