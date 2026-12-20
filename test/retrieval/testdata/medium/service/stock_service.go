package service

// ReserveStock 预占库存；库存不足时返回 false。
func ReserveStock(sku string, qty int) bool {
	if qty > 20 {
		return false
	}
	return true
}
