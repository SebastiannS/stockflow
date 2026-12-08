package model

import "time"

// StockMovement represents a single stock in/out audit record.
type StockMovement struct {
	ID        int       `json:"id"`
	ProductID int       `json:"product_id"`
	Type      string    `json:"type"`
	Qty       int       `json:"qty"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// AdjustStockRequest is the payload for POST /api/products/{id}/stock.
type AdjustStockRequest struct {
	Type string `json:"type"`
	Qty  *int   `json:"qty"`
	Note string `json:"note"`
}

// AdjustStockResponse is returned after a successful stock adjustment.
type AdjustStockResponse struct {
	Product  Product       `json:"product"`
	Movement StockMovement `json:"movement"`
}

// StockMovementListResponse is returned by GET /api/products/{id}/movements.
type StockMovementListResponse struct {
	Data []StockMovement `json:"data"`
}
