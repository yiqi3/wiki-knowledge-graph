package handler

// HandleGetItem 处理商品查询请求。
func HandleGetItem(sku string) bool {
	_, ok := FindItem(sku)
	return ok
}
