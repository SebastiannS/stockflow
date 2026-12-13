package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow-backend/internal/model"
)

// StockRepository reads movement history and runs stock adjustment transactions.
type StockRepository struct {
	pool *pgxpool.Pool
}

func NewStockRepository(pool *pgxpool.Pool) *StockRepository {
	return &StockRepository{pool: pool}
}

// StockAdjustment executes the stock queries on one PostgreSQL transaction.
type StockAdjustment struct {
	tx pgx.Tx
}

// WithAdjustment runs the requested work and commits only if it succeeds.
func (r *StockRepository) WithAdjustment(ctx context.Context, run func(*StockAdjustment) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err := run(&StockAdjustment{tx: tx}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (a *StockAdjustment) LockProductStock(ctx context.Context, productID int) (int, error) {
	var stock int
	err := a.tx.QueryRow(ctx, `
		SELECT stock
		FROM products
		WHERE id = $1
		FOR UPDATE
	`, productID).Scan(&stock)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrProductNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("lock product: %w", err)
	}
	return stock, nil
}

func (a *StockAdjustment) UpdateStock(ctx context.Context, productID, delta int) (model.Product, error) {
	var p model.Product
	err := a.tx.QueryRow(ctx, `
		UPDATE products
		SET stock = stock + $1
		WHERE id = $2 AND stock + $1 >= 0
		RETURNING id, sku, name, price, stock, is_active, created_at
	`, delta, productID).Scan(
		&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt,
	)
	if err != nil {
		return model.Product{}, fmt.Errorf("update stock: %w", err)
	}
	return p, nil
}

func (a *StockAdjustment) InsertMovement(ctx context.Context, productID int, moveType string, qty int, note string) (model.StockMovement, error) {
	var m model.StockMovement
	err := a.tx.QueryRow(ctx, `
		INSERT INTO stock_movements (product_id, type, qty, note)
		VALUES ($1, $2, $3, $4)
		RETURNING id, product_id, type, qty, COALESCE(note, ''), created_at
	`, productID, moveType, qty, note).Scan(
		&m.ID, &m.ProductID, &m.Type, &m.Qty, &m.Note, &m.CreatedAt,
	)
	if err != nil {
		return model.StockMovement{}, fmt.Errorf("insert stock movement: %w", err)
	}
	return m, nil
}

func (r *StockRepository) ListMovements(ctx context.Context, productID int) (model.StockMovementListResponse, error) {
	rows, err := r.pool.Query(ctx, `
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
