# 库存服务架构

请求经 router/routes.go 进入 handler，再调用 service 层；配置在 config/settings.go 定义。
库存不足时 ReserveStock 返回 false，CreateOrder 终止下单。
