package service

import (
	"context"
	"errors"
	"strings"

	"stockflow-backend/internal/model"
	"stockflow-backend/internal/repository"
)

var (
	ErrValidation        = errors.New("validation error")
	ErrNotFound          = errors.New("not found")
	ErrDuplicateSKU      = errors.New("duplicate sku")
	ErrSKUUsedInOrder    = errors.New("sku is used in a sales order")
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

// ProductService handles product business rules.
type ProductService struct {
	repo *repository.ProductRepository
}

// NewProductService creates a new ProductService.
func NewProductService(repo *repository.ProductRepository) *ProductService {
	return &ProductService{repo: repo}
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
	return s.repo.List(ctx, strings.TrimSpace(search), page, limit)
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

	product, err := s.repo.Insert(ctx, sku, name, *req.Price, stock, isActive)
	if errors.Is(err, repository.ErrDuplicateSKU) {
		return model.Product{}, ErrDuplicateSKU
	}
	return product, err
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

	product, err := s.repo.Update(ctx, id, sku, name, *req.Price, req.IsActive)
	switch {
	case errors.Is(err, repository.ErrProductNotFound):
		return model.Product{}, ErrNotFound
	case errors.Is(err, repository.ErrDuplicateSKU):
		return model.Product{}, ErrDuplicateSKU
	case errors.Is(err, repository.ErrSKUUsedInOrder):
		return model.Product{}, ErrSKUUsedInOrder
	default:
		return product, err
	}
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
