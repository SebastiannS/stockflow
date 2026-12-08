package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow-backend/internal/model"
)

var ErrOrderAlreadyCancelled = errors.New("order already cancelled")

// OrderService handles atomic order creation, cancellation, and retrieval.
type OrderService struct {
	pool *pgxpool.Pool
}

// NewOrderService creates a new OrderService.
func NewOrderService(pool *pgxpool.Pool) *OrderService {
	return &OrderService{pool: pool}
}

type lockedProduct struct {
	id    int
	sku   string
	price int
	stock int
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

	// Sort SKUs deterministically so concurrent transactions lock rows in the same order (prevents deadlocks).
	sort.Slice(items, func(i, j int) bool {
		return items[i].sku < items[j].sku
	})
	sort.Strings(skus)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.SalesOrder{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	rows, err := tx.Query(ctx, `
		SELECT id, sku, price, stock
		FROM products
		WHERE sku = ANY($1)
		ORDER BY sku ASC
		FOR UPDATE
	`, skus)
	if err != nil {
		return model.SalesOrder{}, fmt.Errorf("lock products: %w", err)
	}

	productMap := make(map[string]lockedProduct, len(skus))
	for rows.Next() {
		var lp lockedProduct
		if err := rows.Scan(&lp.id, &lp.sku, &lp.price, &lp.stock); err != nil {
			rows.Close()
			return model.SalesOrder{}, fmt.Errorf("scan locked product: %w", err)
		}
		productMap[lp.sku] = lp
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return model.SalesOrder{}, fmt.Errorf("iterate locked products: %w", err)
	}
	rows.Close()

	// Validate all SKUs exist before checking stock or writing anything.
	for _, it := range items {
		if _, ok := productMap[it.sku]; !ok {
			return model.SalesOrder{}, &ValidationError{Message: fmt.Sprintf("unknown sku: %s", it.sku)}
		}
	}

	// Check stock sufficiency for all items before mutating anything.
	total := 0
	for _, it := range items {
		lp := productMap[it.sku]
		if lp.stock < it.qty {
			return model.SalesOrder{}, &InsufficientStockError{
				SKU:       it.sku,
				Available: lp.stock,
			}
		}
		total += lp.price * it.qty
	}

	var order model.SalesOrder
	err = tx.QueryRow(ctx, `
		INSERT INTO sales_orders (customer, status, total)
		VALUES ($1, 'CREATED', $2)
		RETURNING id, customer, status, total, created_at, cancelled_at
	`, customer, total).Scan(
		&order.ID, &order.Customer, &order.Status, &order.Total, &order.CreatedAt, &order.CancelledAt,
	)
	if err != nil {
		return model.SalesOrder{}, fmt.Errorf("insert sales_order: %w", err)
	}

	orderNote := fmt.Sprintf("Order #%d", order.ID)
	order.Items = make([]model.SalesOrderItem, 0, len(items))

	for _, it := range items {
		lp := productMap[it.sku]

		// Guard inside the UPDATE so stock can never go negative.
		tag, err := tx.Exec(ctx, `
			UPDATE products
			SET stock = stock - $1
			WHERE id = $2 AND stock >= $1
		`, it.qty, lp.id)
		if err != nil {
			return model.SalesOrder{}, fmt.Errorf("decrement stock for %s: %w", it.sku, err)
		}
		if tag.RowsAffected() == 0 {
			return model.SalesOrder{}, &InsufficientStockError{
				SKU:       it.sku,
				Available: lp.stock,
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_movements (product_id, type, qty, note)
			VALUES ($1, 'out', $2, $3)
		`, lp.id, it.qty, orderNote); err != nil {
			return model.SalesOrder{}, fmt.Errorf("insert stock_movement for %s: %w", it.sku, err)
		}

		var persistedItem model.SalesOrderItem
		if err := tx.QueryRow(ctx, `
			INSERT INTO sales_order_items (order_id, sku, qty, unit_price)
			VALUES ($1, $2, $3, $4)
			RETURNING id, order_id, sku, qty, unit_price
		`, order.ID, it.sku, it.qty, lp.price).Scan(
			&persistedItem.ID, &persistedItem.OrderID, &persistedItem.SKU, &persistedItem.Qty, &persistedItem.UnitPrice,
		); err != nil {
			return model.SalesOrder{}, fmt.Errorf("insert order item %s: %w", it.sku, err)
		}
		order.Items = append(order.Items, persistedItem)
	}

	if err := tx.Commit(ctx); err != nil {
		return model.SalesOrder{}, fmt.Errorf("commit order tx: %w", err)
	}

	return order, nil
}

// Cancel marks an order as CANCELLED and atomically restores product stock.
func (s *OrderService) Cancel(ctx context.Context, orderID int) (model.SalesOrder, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.SalesOrder{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var order model.SalesOrder
	err = tx.QueryRow(ctx, `
		SELECT id, customer, status, total, created_at, cancelled_at
		FROM sales_orders
		WHERE id = $1
		FOR UPDATE
	`, orderID).Scan(
		&order.ID, &order.Customer, &order.Status, &order.Total, &order.CreatedAt, &order.CancelledAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.SalesOrder{}, ErrNotFound
		}
		return model.SalesOrder{}, fmt.Errorf("lock order: %w", err)
	}

	if order.Status == "CANCELLED" {
		return model.SalesOrder{}, ErrOrderAlreadyCancelled
	}

	rows, err := tx.Query(ctx, `
		SELECT id, order_id, sku, qty, unit_price
		FROM sales_order_items
		WHERE order_id = $1
		ORDER BY sku ASC
	`, orderID)
	if err != nil {
		return model.SalesOrder{}, fmt.Errorf("query order items: %w", err)
	}

	order.Items = make([]model.SalesOrderItem, 0)
	for rows.Next() {
		var it model.SalesOrderItem
		if err := rows.Scan(&it.ID, &it.OrderID, &it.SKU, &it.Qty, &it.UnitPrice); err != nil {
			rows.Close()
			return model.SalesOrder{}, fmt.Errorf("scan order item: %w", err)
		}
		order.Items = append(order.Items, it)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return model.SalesOrder{}, fmt.Errorf("iterate order items: %w", err)
	}
	rows.Close()

	cancelNote := fmt.Sprintf("Cancel Order #%d", order.ID)
	for _, it := range order.Items {
		var productID int
		if err := tx.QueryRow(ctx, `
			UPDATE products
			SET stock = stock + $1
			WHERE sku = $2
			RETURNING id
		`, it.Qty, it.SKU).Scan(&productID); err != nil {
			return model.SalesOrder{}, fmt.Errorf("restore stock for %s: %w", it.SKU, err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_movements (product_id, type, qty, note)
			VALUES ($1, 'in', $2, $3)
		`, productID, it.Qty, cancelNote); err != nil {
			return model.SalesOrder{}, fmt.Errorf("insert cancel movement for %s: %w", it.SKU, err)
		}
	}

	err = tx.QueryRow(ctx, `
		UPDATE sales_orders
		SET status = 'CANCELLED', cancelled_at = now()
		WHERE id = $1
		RETURNING status, cancelled_at
	`, orderID).Scan(&order.Status, &order.CancelledAt)
	if err != nil {
		return model.SalesOrder{}, fmt.Errorf("update order status: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return model.SalesOrder{}, fmt.Errorf("commit cancel tx: %w", err)
	}

	return order, nil
}

// GetByID returns a single order with its line items.
func (s *OrderService) GetByID(ctx context.Context, orderID int) (model.SalesOrder, error) {
	var order model.SalesOrder
	err := s.pool.QueryRow(ctx, `
		SELECT id, customer, status, total, created_at, cancelled_at
		FROM sales_orders
		WHERE id = $1
	`, orderID).Scan(
		&order.ID, &order.Customer, &order.Status, &order.Total, &order.CreatedAt, &order.CancelledAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.SalesOrder{}, ErrNotFound
		}
		return model.SalesOrder{}, fmt.Errorf("query order: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, order_id, sku, qty, unit_price
		FROM sales_order_items
		WHERE order_id = $1
		ORDER BY id ASC
	`, orderID)
	if err != nil {
		return model.SalesOrder{}, fmt.Errorf("query order items: %w", err)
	}
	defer rows.Close()

	order.Items = make([]model.SalesOrderItem, 0)
	for rows.Next() {
		var it model.SalesOrderItem
		if err := rows.Scan(&it.ID, &it.OrderID, &it.SKU, &it.Qty, &it.UnitPrice); err != nil {
			return model.SalesOrder{}, fmt.Errorf("scan order item: %w", err)
		}
		order.Items = append(order.Items, it)
	}
	if err := rows.Err(); err != nil {
		return model.SalesOrder{}, fmt.Errorf("iterate order items: %w", err)
	}

	return order, nil
}

// List returns all sales orders newest first (with their items).
func (s *OrderService) List(ctx context.Context) (model.OrderListResponse, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, customer, status, total, created_at, cancelled_at
		FROM sales_orders
		ORDER BY created_at DESC, id DESC
	`)
	if err != nil {
		return model.OrderListResponse{}, fmt.Errorf("query orders: %w", err)
	}
	defer rows.Close()

	orders := make([]model.SalesOrder, 0)
	for rows.Next() {
		var o model.SalesOrder
		if err := rows.Scan(&o.ID, &o.Customer, &o.Status, &o.Total, &o.CreatedAt, &o.CancelledAt); err != nil {
			return model.OrderListResponse{}, fmt.Errorf("scan order: %w", err)
		}
		o.Items = make([]model.SalesOrderItem, 0)
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return model.OrderListResponse{}, fmt.Errorf("iterate orders: %w", err)
	}

	return model.OrderListResponse{Data: orders}, nil
}
