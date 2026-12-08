package model

import "time"

// OrderItemRequest represents a single line item in POST /api/orders.
type OrderItemRequest struct {
	SKU string `json:"sku"`
	Qty *int   `json:"qty"`
}

// CreateOrderRequest is the payload for POST /api/orders.
type CreateOrderRequest struct {
	Customer string             `json:"customer"`
	Items    []OrderItemRequest `json:"items"`
}

// SalesOrderItem represents a persisted order line item.
type SalesOrderItem struct {
	ID        int    `json:"id"`
	OrderID   int    `json:"order_id"`
	SKU       string `json:"sku"`
	Qty       int    `json:"qty"`
	UnitPrice int    `json:"unit_price"`
}

// SalesOrder represents a sales order with its line items.
type SalesOrder struct {
	ID          int              `json:"id"`
	Customer    string           `json:"customer"`
	Status      string           `json:"status"`
	Total       int              `json:"total"`
	CreatedAt   time.Time        `json:"created_at"`
	CancelledAt *time.Time       `json:"cancelled_at"`
	Items       []SalesOrderItem `json:"items"`
}

// OrderListResponse is returned by GET /api/orders.
type OrderListResponse struct {
	Data []SalesOrder `json:"data"`
}
