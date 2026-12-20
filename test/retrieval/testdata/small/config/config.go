package config

// Config 定义服务配置：监听端口与数据目录。
type Config struct {
	Port    int
	DataDir string
}

// Default 返回默认配置值。
func Default() Config {
	return Config{Port: 8080, DataDir: ".data"}
}
