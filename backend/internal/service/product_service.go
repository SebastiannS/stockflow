package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow-backend/internal/model"
	"stockflow-backend/internal/repository"
)

var (
	ErrValidation        = errors.New("validation error")
	ErrNotFound          = errors.New("not found")
	ErrDuplicateSKU      = errors.New("duplicate sku")
	ErrProductHasHistory = errors.New("product has history")
)

// ValidationError carries a human-readable validation message.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func (e *ValidationError) Unwrap() error {
	return ErrValidation
}

// ProductService handles product persistence and business rules.
type ProductService struct {
	pool *pgxpool.Pool
	repo *repository.ProductRepository
}

// NewProductService creates a new ProductService.
func NewProductService(pool *pgxpool.Pool, repo *repository.ProductRepository) *ProductService {
	return &ProductService{pool: pool, repo: repo}
}

// List returns paginated products matching an optional case-insensitive search on sku or name.
func (s *ProductService) List(ctx context.Context, search string, page, limit int) (model.ProductListResponse, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit
	searchPattern := "%" + strings.TrimSpace(search) + "%"

	var total int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM products
		WHERE ($1 = '%%' OR sku ILIKE $1 OR name ILIKE $1)
	`, searchPattern).Scan(&total)
	if err != nil {
		return model.ProductListResponse{}, fmt.Errorf("count products: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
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

// Create validates and inserts a new product.
func (s *ProductService) Create(ctx context.Context, req model.CreateProductRequest) (model.Product, error) {
	sku := strings.TrimSpace(req.SKU)
	name := strings.TrimSpace(req.Name)

	if sku == "" {
		return model.Product{}, &ValidationError{Message: "sku is required"}
	}
	if name == "" {
		return model.Product{}, &ValidationError{Message: "name is required"}
	}
	if req.Price == nil || *req.Price < 0 {
		return model.Product{}, &ValidationError{Message: "price must be an integer >= 0"}
	}

	stock := 0
	if req.Stock != nil {
		if *req.Stock < 0 {
			return model.Product{}, &ValidationError{Message: "stock must be >= 0"}
		}
		stock = *req.Stock
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	var p model.Product
	err := s.pool.QueryRow(ctx, `
		INSERT INTO products (sku, name, price, stock, is_active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, sku, name, price, stock, is_active, created_at
	`, sku, name, *req.Price, stock, isActive).Scan(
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

// Update modifies an existing product's sku, name, price, and active status.
func (s *ProductService) Update(ctx context.Context, id int, req model.UpdateProductRequest) (model.Product, error) {
	sku := strings.TrimSpace(req.SKU)
	name := strings.TrimSpace(req.Name)

	if sku == "" {
		return model.Product{}, &ValidationError{Message: "sku is required"}
	}
	if name == "" {
		return model.Product{}, &ValidationError{Message: "name is required"}
	}
	if req.Price == nil || *req.Price < 0 {
		return model.Product{}, &ValidationError{Message: "price must be an integer >= 0"}
	}

	var p model.Product
	var err error
	if req.IsActive != nil {
		err = s.pool.QueryRow(ctx, `
			UPDATE products
			SET sku = $1, name = $2, price = $3, is_active = $4
			WHERE id = $5
			RETURNING id, sku, name, price, stock, is_active, created_at
		`, sku, name, *req.Price, *req.IsActive, id).Scan(
			&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt,
		)
	} else {
		err = s.pool.QueryRow(ctx, `
			UPDATE products
			SET sku = $1, name = $2, price = $3
			WHERE id = $4
			RETURNING id, sku, name, price, stock, is_active, created_at
		`, sku, name, *req.Price, id).Scan(
			&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt,
		)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Product{}, ErrNotFound
		}
		if isUniqueViolation(err) {
			return model.Product{}, ErrDuplicateSKU
		}
		return model.Product{}, fmt.Errorf("update product: %w", err)
	}

	err = s.pool.QueryRow(ctx, `
		SELECT MAX(created_at)
		FROM stock_movements
		WHERE product_id = $1
	`, p.ID).Scan(&p.LastMovementAt)
	if err != nil {
		return model.Product{}, fmt.Errorf("query last_movement_at: %w", err)
	}

	return p, nil
}

// Delete removes a product only if it has no movement history or order references.
func (s *ProductService) Delete(ctx context.Context, id int) error {
	exists, err := s.repo.Exists(ctx, id)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}

	hasHistory, err := s.repo.HasMovementHistory(ctx, id)
	if err != nil {
		return err
	}
	if hasHistory {
		return ErrProductHasHistory
	}

	deleted, err := s.repo.DeleteByID(ctx, id)
	if errors.Is(err, repository.ErrProductReferenced) {
		return ErrProductHasHistory
	}
	if err != nil {
		return err
	}
	if !deleted {
		return ErrNotFound
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
