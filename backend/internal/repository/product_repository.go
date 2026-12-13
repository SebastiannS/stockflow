package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow-backend/internal/model"
)

// ErrProductReferenced indicates a product is still referenced by other rows.
var ErrProductReferenced = errors.New("product is referenced")

// ErrProductNotFound indicates a query found no product with the given ID.
var ErrProductNotFound = errors.New("product not found")

// ErrDuplicateSKU indicates the requested SKU already exists.
var ErrDuplicateSKU = errors.New("duplicate sku")

// ErrSKUUsedInOrder indicates a sales order still references the SKU.
var ErrSKUUsedInOrder = errors.New("sku is used in a sales order")

// ProductRepository provides access to product data in PostgreSQL.
type ProductRepository struct {
	pool *pgxpool.Pool
}

func NewProductRepository(pool *pgxpool.Pool) *ProductRepository {
	return &ProductRepository{pool: pool}
}

func (r *ProductRepository) List(ctx context.Context, search string, page, limit int) (model.ProductListResponse, error) {
	offset := (page - 1) * limit
	searchPattern := "%" + search + "%"

	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM products
		WHERE ($1 = '%%' OR sku ILIKE $1 OR name ILIKE $1)
	`, searchPattern).Scan(&total)
	if err != nil {
		return model.ProductListResponse{}, fmt.Errorf("count products: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT
			p.id,
			p.sku,
			p.name,
			p.price,
			p.stock,
			p.is_active,
			p.created_at,
			MAX(sm.created_at) AS last_movement_at
		FROM products p
		LEFT JOIN stock_movements sm ON sm.product_id = p.id
		WHERE ($1 = '%%' OR p.sku ILIKE $1 OR p.name ILIKE $1)
		GROUP BY p.id
		ORDER BY p.id ASC
		LIMIT $2 OFFSET $3
	`, searchPattern, limit, offset)
	if err != nil {
		return model.ProductListResponse{}, fmt.Errorf("query products: %w", err)
	}
	defer rows.Close()

	products := make([]model.Product, 0)
	for rows.Next() {
		var p model.Product
		if err := rows.Scan(
			&p.ID,
			&p.SKU,
			&p.Name,
			&p.Price,
			&p.Stock,
			&p.IsActive,
			&p.CreatedAt,
			&p.LastMovementAt,
		); err != nil {
			return model.ProductListResponse{}, fmt.Errorf("scan product: %w", err)
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return model.ProductListResponse{}, fmt.Errorf("iterate products: %w", err)
	}

	return model.ProductListResponse{
		Data:  products,
		Page:  page,
		Limit: limit,
		Total: total,
	}, nil
}

func (r *ProductRepository) Insert(ctx context.Context, sku, name string, price, stock int, isActive bool) (model.Product, error) {
	var p model.Product
	err := r.pool.QueryRow(ctx, `
		INSERT INTO products (sku, name, price, stock, is_active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, sku, name, price, stock, is_active, created_at
	`, sku, name, price, stock, isActive).Scan(
		&p.ID,
		&p.SKU,
		&p.Name,
		&p.Price,
		&p.Stock,
		&p.IsActive,
		&p.CreatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return model.Product{}, ErrDuplicateSKU
		}
		return model.Product{}, fmt.Errorf("insert product: %w", err)
	}

	return p, nil
}

func (r *ProductRepository) Update(ctx context.Context, id int, sku, name string, price int, isActive *bool) (model.Product, error) {
	var p model.Product
	var err error
	if isActive != nil {
		err = r.pool.QueryRow(ctx, `
			UPDATE products
			SET sku = $1, name = $2, price = $3, is_active = $4
			WHERE id = $5
			RETURNING id, sku, name, price, stock, is_active, created_at
		`, sku, name, price, *isActive, id).Scan(
			&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt,
		)
	} else {
		err = r.pool.QueryRow(ctx, `
			UPDATE products
			SET sku = $1, name = $2, price = $3
			WHERE id = $4
			RETURNING id, sku, name, price, stock, is_active, created_at
		`, sku, name, price, id).Scan(
			&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt,
		)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Product{}, ErrProductNotFound
		}
		if isUniqueViolation(err) {
			return model.Product{}, ErrDuplicateSKU
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" &&
			pgErr.TableName == "sales_order_items" && pgErr.ConstraintName == "sales_order_items_sku_fkey" {
			return model.Product{}, ErrSKUUsedInOrder
		}
		return model.Product{}, fmt.Errorf("update product: %w", err)
	}

	err = r.pool.QueryRow(ctx, `
		SELECT MAX(created_at)
		FROM stock_movements
		WHERE product_id = $1
	`, p.ID).Scan(&p.LastMovementAt)
	if err != nil {
		return model.Product{}, fmt.Errorf("query last_movement_at: %w", err)
	}

	return p, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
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
