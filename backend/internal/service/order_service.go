package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"stockflow-backend/internal/model"
	"stockflow-backend/internal/repository"
)

var ErrOrderAlreadyCancelled = errors.New("order already cancelled")

// OrderService handles atomic order creation, cancellation, and retrieval.
type OrderService struct {
	repo *repository.OrderRepository
}

func NewOrderService(repo *repository.OrderRepository) *OrderService {
	return &OrderService{repo: repo}
}

// Create validates the order, locks products in deterministic SKU order,
// verifies stock, computes total server-side, and writes order + items + movements atomically.
func (s *OrderService) Create(ctx context.Context, req model.CreateOrderRequest) (model.SalesOrder, error) {
	customer := strings.TrimSpace(req.Customer)
	if customer == "" {
		return model.SalesOrder{}, &ValidationError{Message: "customer is required"}
	}
	if len(req.Items) == 0 {
		return model.SalesOrder{}, &ValidationError{Message: "items must not be empty"}
	}

	type normalizedItem struct {
		sku string
		qty int
	}

	seenSKUs := make(map[string]bool, len(req.Items))
	items := make([]normalizedItem, 0, len(req.Items))
	skus := make([]string, 0, len(req.Items))

	for _, it := range req.Items {
		sku := strings.TrimSpace(it.SKU)
		if sku == "" {
			return model.SalesOrder{}, &ValidationError{Message: "item sku is required"}
		}
		if seenSKUs[sku] {
			return model.SalesOrder{}, &ValidationError{Message: fmt.Sprintf("duplicate sku in order: %s", sku)}
		}
		if it.Qty == nil || *it.Qty <= 0 {
			return model.SalesOrder{}, &ValidationError{Message: fmt.Sprintf("qty for %s must be > 0", sku)}
		}
		seenSKUs[sku] = true
		items = append(items, normalizedItem{sku: sku, qty: *it.Qty})
		skus = append(skus, sku)
	}

	// Keep the response item order and stock update order stable.
	sort.Slice(items, func(i, j int) bool { return items[i].sku < items[j].sku })

	var order model.SalesOrder
	err := s.repo.WithTransaction(ctx, func(tx *repository.OrderTransaction) error {
		products, err := tx.LockProducts(ctx, skus)
		if err != nil {
			return err
		}
		for _, item := range items {
			if _, ok := products[item.sku]; !ok {
				return &ValidationError{Message: fmt.Sprintf("unknown sku: %s", item.sku)}
			}
		}
		total := 0
		for _, item := range items {
			product := products[item.sku]
			if product.Stock < item.qty {
				return &InsufficientStockError{SKU: item.sku, Available: product.Stock}
			}
			total += product.Price * item.qty
		}

		order, err = tx.InsertOrder(ctx, customer, total)
		if err != nil {
			return err
		}
		note := fmt.Sprintf("Order #%d", order.ID)
		order.Items = make([]model.SalesOrderItem, 0, len(items))
		for _, item := range items {
			product := products[item.sku]
			updated, err := tx.DecreaseStock(ctx, product.ID, item.qty)
			if err != nil {
				return err
			}
			if !updated {
				return &InsufficientStockError{SKU: item.sku, Available: product.Stock}
			}
			if err := tx.InsertMovement(ctx, product.ID, "out", item.qty, note); err != nil {
				return err
			}
			persisted, err := tx.InsertItem(ctx, order.ID, item.sku, item.qty, product.Price)
			if err != nil {
				return err
			}
			order.Items = append(order.Items, persisted)
		}
		return nil
	})
	if err != nil {
		return model.SalesOrder{}, err
	}
	return order, nil
}

// Cancel marks an order as CANCELLED and atomically restores product stock.
func (s *OrderService) Cancel(ctx context.Context, orderID int) (model.SalesOrder, error) {
	var order model.SalesOrder
	err := s.repo.WithTransaction(ctx, func(tx *repository.OrderTransaction) error {
		var err error
		order, err = tx.LockOrder(ctx, orderID)
		if err != nil {
			return err
		}
		if order.Status == "CANCELLED" {
			return ErrOrderAlreadyCancelled
		}
		order.Items, err = tx.ListItemsBySKU(ctx, orderID)
		if err != nil {
			return err
		}
		note := fmt.Sprintf("Cancel Order #%d", order.ID)
		for _, item := range order.Items {
			productID, err := tx.RestoreStock(ctx, item.SKU, item.Qty)
			if err != nil {
				return err
			}
			if err := tx.InsertMovement(ctx, productID, "in", item.Qty, note); err != nil {
				return err
			}
		}
		order.Status, order.CancelledAt, err = tx.MarkCancelled(ctx, orderID)
		return err
	})
	if errors.Is(err, repository.ErrOrderNotFound) {
		return model.SalesOrder{}, ErrNotFound
	}
	if err != nil {
		return model.SalesOrder{}, err
	}
	return order, nil
}

func (s *OrderService) GetByID(ctx context.Context, orderID int) (model.SalesOrder, error) {
	order, err := s.repo.GetByID(ctx, orderID)
	if errors.Is(err, repository.ErrOrderNotFound) {
		return model.SalesOrder{}, ErrNotFound
	}
	return order, err
}

func (s *OrderService) List(ctx context.Context) (model.OrderListResponse, error) {
	return s.repo.List(ctx)
}
