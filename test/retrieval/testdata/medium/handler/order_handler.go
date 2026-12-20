package handler

// HandleCreateOrder 处理创建订单请求，调用订单服务。
func HandleCreateOrder(sku string, qty int) bool {
	return CreateOrder(sku, qty)
}
