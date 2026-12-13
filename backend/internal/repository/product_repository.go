package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrProductReferenced indicates a product is still referenced by other rows.
var ErrProductReferenced = errors.New("product is referenced")

// ProductRepository provides access to product data in PostgreSQL.
type ProductRepository struct {
	pool *pgxpool.Pool
}

func NewProductRepository(pool *pgxpool.Pool) *ProductRepository {
	return &ProductRepository{pool: pool}
}

func (r *ProductRepository) Exists(ctx context.Context, id int) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM products WHERE id = $1)`, id).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check product exists: %w", err)
	}
	return exists, nil
}

func (r *ProductRepository) HasMovementHistory(ctx context.Context, id int) (bool, error) {
	var hasHistory bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM stock_movements WHERE product_id = $1)
	`, id).Scan(&hasHistory)
	if err != nil {
		return false, fmt.Errorf("check stock_movements: %w", err)
	}
	return hasHistory, nil
}

func (r *ProductRepository) DeleteByID(ctx context.Context, id int) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return false, ErrProductReferenced
		}
		return false, fmt.Errorf("delete product: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}
