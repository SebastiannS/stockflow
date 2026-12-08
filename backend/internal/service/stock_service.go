package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow-backend/internal/model"
)

var ErrInsufficientStock = errors.New("insufficient stock")

// InsufficientStockError carries the SKU (if applicable) and available stock count.
type InsufficientStockError struct {
	SKU       string
	Available int
}

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf("insufficient stock (available: %d)", e.Available)
}

func (e *InsufficientStockError) Unwrap() error {
	return ErrInsufficientStock
}

// StockService handles atomic stock adjustments and movement history queries.
type StockService struct {
	pool *pgxpool.Pool
}

// NewStockService creates a new StockService.
func NewStockService(pool *pgxpool.Pool) *StockService {
	return &StockService{pool: pool}
}

// Adjust atomically updates product stock and writes a stock_movements row in one transaction.
func (s *StockService) Adjust(ctx context.Context, productID int, req model.AdjustStockRequest) (model.AdjustStockResponse, error) {
	moveType := strings.TrimSpace(req.Type)
	if moveType != "in" && moveType != "out" {
		return model.AdjustStockResponse{}, &ValidationError{Message: "type must be 'in' or 'out'"}
	}
	if req.Qty == nil || *req.Qty <= 0 {
		return model.AdjustStockResponse{}, &ValidationError{Message: "qty must be an integer > 0"}
	}
	qty := *req.Qty
	note := strings.TrimSpace(req.Note)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.AdjustStockResponse{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var currentStock int
	err = tx.QueryRow(ctx, `
		SELECT stock
		FROM products
		WHERE id = $1
		FOR UPDATE
	`, productID).Scan(&currentStock)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.AdjustStockResponse{}, ErrNotFound
		}
		return model.AdjustStockResponse{}, fmt.Errorf("lock product: %w", err)
	}

	if moveType == "out" && currentStock < qty {
		return model.AdjustStockResponse{}, &InsufficientStockError{Available: currentStock}
	}

	delta := qty
	if moveType == "out" {
		delta = -qty
	}

	var p model.Product
	err = tx.QueryRow(ctx, `
		UPDATE products
		SET stock = stock + $1
		WHERE id = $2 AND stock + $1 >= 0
		RETURNING id, sku, name, price, stock, is_active, created_at
	`, delta, productID).Scan(
		&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt,
	)
	if err != nil {
		return model.AdjustStockResponse{}, fmt.Errorf("update stock: %w", err)
	}

	var m model.StockMovement
	err = tx.QueryRow(ctx, `
		INSERT INTO stock_movements (product_id, type, qty, note)
		VALUES ($1, $2, $3, $4)
		RETURNING id, product_id, type, qty, COALESCE(note, ''), created_at
	`, productID, moveType, qty, note).Scan(
		&m.ID, &m.ProductID, &m.Type, &m.Qty, &m.Note, &m.CreatedAt,
	)
	if err != nil {
		return model.AdjustStockResponse{}, fmt.Errorf("insert stock movement: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return model.AdjustStockResponse{}, fmt.Errorf("commit tx: %w", err)
	}

	mCreatedAt := m.CreatedAt
	p.LastMovementAt = &mCreatedAt

	return model.AdjustStockResponse{
		Product:  p,
		Movement: m,
	}, nil
}

// ListMovements returns stock movement history for a product, newest first.
func (s *StockService) ListMovements(ctx context.Context, productID int) (model.StockMovementListResponse, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM products WHERE id = $1)`, productID).Scan(&exists); err != nil {
		return model.StockMovementListResponse{}, fmt.Errorf("check product exists: %w", err)
	}
	if !exists {
		return model.StockMovementListResponse{}, ErrNotFound
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, product_id, type, qty, COALESCE(note, ''), created_at
		FROM stock_movements
		WHERE product_id = $1
		ORDER BY created_at DESC, id DESC
	`, productID)
	if err != nil {
		return model.StockMovementListResponse{}, fmt.Errorf("query movements: %w", err)
	}
	defer rows.Close()

	movements := make([]model.StockMovement, 0)
	for rows.Next() {
		var m model.StockMovement
		if err := rows.Scan(&m.ID, &m.ProductID, &m.Type, &m.Qty, &m.Note, &m.CreatedAt); err != nil {
			return model.StockMovementListResponse{}, fmt.Errorf("scan movement: %w", err)
		}
		movements = append(movements, m)
	}
	if err := rows.Err(); err != nil {
		return model.StockMovementListResponse{}, fmt.Errorf("iterate movements: %w", err)
	}

	return model.StockMovementListResponse{Data: movements}, nil
}
