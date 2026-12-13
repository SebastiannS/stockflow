package model

type DailySalesReport struct {
	Date       string `json:"date"`
	OrderCount int64  `json:"order_count"`
	TotalSales int64  `json:"total_sales"`
}
