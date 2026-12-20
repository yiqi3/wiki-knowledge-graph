package model

// Item 表示库存商品：SKU、名称、库存数量与单价（分）。
type Item struct {
	SKU        string
	Name       string
	Quantity   int
	PriceCents int
}
