package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"stockflow-backend/internal/model"
	"stockflow-backend/internal/repository"
)

var ErrOrderAlreadyCancelled = errors.New("order already cancelled")
var ErrIdempotencyConflict = errors.New("idempotency key was already used with a different order")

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
	return s.CreateWithIdempotency(ctx, req, "")
}

// CreateWithIdempotency replays a completed order when the same request key is used again.
func (s *OrderService) CreateWithIdempotency(ctx context.Context, req model.CreateOrderRequest, key string) (model.SalesOrder, error) {
	if len(key) > 255 {
		return model.SalesOrder{}, &ValidationError{Message: "Idempotency-Key must be at most 255 bytes"}
	}
	customer := strings.TrimSpace(req.Customer)
	if customer == "" {
		return model.SalesOrder{}, &ValidationError{Message: "customer is required"}
	}
	if len(req.Items) == 0 {
		return model.SalesOrder{}, &ValidationError{Message: "items must not be empty"}
	}

	type normalizedItem struct {
		SKU string `json:"sku"`
		Qty int    `json:"qty"`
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
		items = append(items, normalizedItem{SKU: sku, Qty: *it.Qty})
		skus = append(skus, sku)
	}

	// Keep the response item order and stock update order stable.
	sort.Slice(items, func(i, j int) bool { return items[i].SKU < items[j].SKU })

	var fingerprint string
	if key != "" {
		payload, err := json.Marshal(struct {
			Customer string           `json:"customer"`
			Items    []normalizedItem `json:"items"`
		}{Customer: customer, Items: items})
		if err != nil {
			return model.SalesOrder{}, fmt.Errorf("encode order for idempotency: %w", err)
		}
		sum := sha256.Sum256(payload)
		fingerprint = hex.EncodeToString(sum[:])
	}

	var order model.SalesOrder
	err := s.repo.WithTransaction(ctx, func(tx *repository.OrderTransaction) error {
		if key != "" {
			claimed, err := tx.ClaimOrderKey(ctx, key, fingerprint)
			if err != nil {
				return err
			}
			if !claimed {
				previousHash, previousOrder, err := tx.ReadOrderResult(ctx, key)
				if err != nil {
					return err
				}
				if previousHash != fingerprint {
					return ErrIdempotencyConflict
				}
				order = previousOrder
				return nil
			}
		}

		products, err := tx.LockProducts(ctx, skus)
		if err != nil {
			return err
		}
		for _, item := range items {
			if _, ok := products[item.SKU]; !ok {
				return &ValidationError{Message: fmt.Sprintf("unknown sku: %s", item.SKU)}
			}
		}
		total := 0
		for _, item := range items {
			product := products[item.SKU]
			if product.Stock < item.Qty {
				return &InsufficientStockError{SKU: item.SKU, Available: product.Stock}
			}
			total += product.Price * item.Qty
		}

		order, err = tx.InsertOrder(ctx, customer, total)
		if err != nil {
			return err
		}
		note := fmt.Sprintf("Order #%d", order.ID)
		order.Items = make([]model.SalesOrderItem, 0, len(items))
		for _, item := range items {
			product := products[item.SKU]
			updated, err := tx.DecreaseStock(ctx, product.ID, item.Qty)
			if err != nil {
				return err
			}
			if !updated {
				return &InsufficientStockError{SKU: item.SKU, Available: product.Stock}
			}
			if err := tx.InsertMovement(ctx, product.ID, "out", item.Qty, note); err != nil {
				return err
			}
			persisted, err := tx.InsertItem(ctx, order.ID, item.SKU, item.Qty, product.Price)
			if err != nil {
				return err
			}
			order.Items = append(order.Items, persisted)
		}
		if key != "" {
			return tx.SaveOrderResult(ctx, key, order)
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
