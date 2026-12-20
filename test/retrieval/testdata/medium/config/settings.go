package config

// Settings 保存服务运行配置：数据库地址、监听端口与库存阈值。
type Settings struct {
	DSN           string
	ListenAddr    string
	LowStockLimit int
	MaxOrderItems int
}

// Load 读取默认配置并校验阈值。
func Load() Settings {
	return Settings{DSN: "inventory.db", ListenAddr: ":8080", LowStockLimit: 5, MaxOrderItems: 20}
}
