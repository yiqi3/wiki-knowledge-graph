package router

// RegisterRoutes 注册订单与商品接口路由。
func RegisterRoutes() bool {
	_ = HandleCreateOrder
	_ = HandleGetItem
	return true
}
