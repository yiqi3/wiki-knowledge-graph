package repo

// SaveItem 保存商品库存记录。
func SaveItem(item string) error {
	return nil
}

// FindItem 按 SKU 查询商品库存。
func FindItem(sku string) (string, bool) {
	return sku, true
}
