package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"stockflow-backend/internal/model"
	"stockflow-backend/internal/repository"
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
	repo     *repository.StockRepository
	products *repository.ProductRepository
}

// NewStockService creates a new StockService.
func NewStockService(repo *repository.StockRepository, products *repository.ProductRepository) *StockService {
	return &StockService{repo: repo, products: products}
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

	delta := qty
	if moveType == "out" {
		delta = -qty
	}

	var result model.AdjustStockResponse
	err := s.repo.WithAdjustment(ctx, func(tx *repository.StockAdjustment) error {
		currentStock, err := tx.LockProductStock(ctx, productID)
		if errors.Is(err, repository.ErrProductNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if moveType == "out" && currentStock < qty {
			return &InsufficientStockError{Available: currentStock}
		}

		product, err := tx.UpdateStock(ctx, productID, delta)
		if err != nil {
			return err
		}
		movement, err := tx.InsertMovement(ctx, productID, moveType, qty, note)
		if err != nil {
			return err
		}

		product.LastMovementAt = &movement.CreatedAt
		result = model.AdjustStockResponse{Product: product, Movement: movement}
		return nil
	})
	if err != nil {
		return model.AdjustStockResponse{}, err
	}
	return result, nil
}

// ListMovements returns stock movement history for a product, newest first.
func (s *StockService) ListMovements(ctx context.Context, productID int) (model.StockMovementListResponse, error) {
	exists, err := s.products.Exists(ctx, productID)
	if err != nil {
		return model.StockMovementListResponse{}, err
	}
	if !exists {
		return model.StockMovementListResponse{}, ErrNotFound
	}
	return s.repo.ListMovements(ctx, productID)
}
