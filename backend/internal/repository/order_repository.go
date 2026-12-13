package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow-backend/internal/model"
)

var ErrOrderNotFound = errors.New("order not found")

type OrderRepository struct {
	pool *pgxpool.Pool
}

func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

// OrderTransaction provides operations that share the same database transaction.
type OrderTransaction struct {
	tx pgx.Tx
}

func (r *OrderRepository) WithTransaction(ctx context.Context, run func(*OrderTransaction) error) error {
	return withTransaction(ctx, r.pool, func(tx pgx.Tx) error {
		return run(&OrderTransaction{tx: tx})
	})
}

type LockedOrderProduct struct {
	ID    int
	Price int
	Stock int
}

func (t *OrderTransaction) LockProducts(ctx context.Context, skus []string) (map[string]LockedOrderProduct, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT id, sku, price, stock
		FROM products
		WHERE sku = ANY($1)
		ORDER BY sku ASC
		FOR UPDATE
	`, skus)
	if err != nil {
		return nil, fmt.Errorf("lock products: %w", err)
	}
	defer rows.Close()

	products := make(map[string]LockedOrderProduct, len(skus))
	for rows.Next() {
		var sku string
		var p LockedOrderProduct
		if err := rows.Scan(&p.ID, &sku, &p.Price, &p.Stock); err != nil {
			return nil, fmt.Errorf("scan locked product: %w", err)
		}
		products[sku] = p
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate locked products: %w", err)
	}
	return products, nil
}

func (t *OrderTransaction) InsertOrder(ctx context.Context, customer string, total int) (model.SalesOrder, error) {
	order, err := scanOrder(t.tx.QueryRow(ctx, `
		INSERT INTO sales_orders (customer, status, total)
		VALUES ($1, 'CREATED', $2)
		RETURNING id, customer, status, total, created_at, cancelled_at
	`, customer, total))
	if err != nil {
		return model.SalesOrder{}, fmt.Errorf("insert sales_order: %w", err)
	}
	return order, nil
}

func (t *OrderTransaction) DecreaseStock(ctx context.Context, productID, qty int) (bool, error) {
	tag, err := t.tx.Exec(ctx, `
		UPDATE products
		SET stock = stock - $1
		WHERE id = $2 AND stock >= $1
	`, qty, productID)
	if err != nil {
		return false, fmt.Errorf("decrement product %d stock: %w", productID, err)
	}
	return tag.RowsAffected() > 0, nil
}

func (t *OrderTransaction) InsertMovement(ctx context.Context, productID int, moveType string, qty int, note string) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO stock_movements (product_id, type, qty, note)
		VALUES ($1, $2, $3, $4)
	`, productID, moveType, qty, note)
	if err != nil {
		return fmt.Errorf("insert stock movement for product %d: %w", productID, err)
	}
	return nil
}

func (t *OrderTransaction) InsertItem(ctx context.Context, orderID int, sku string, qty, unitPrice int) (model.SalesOrderItem, error) {
	var item model.SalesOrderItem
	err := t.tx.QueryRow(ctx, `
		INSERT INTO sales_order_items (order_id, sku, qty, unit_price)
		VALUES ($1, $2, $3, $4)
		RETURNING id, order_id, sku, qty, unit_price
	`, orderID, sku, qty, unitPrice).Scan(&item.ID, &item.OrderID, &item.SKU, &item.Qty, &item.UnitPrice)
	if err != nil {
		return model.SalesOrderItem{}, fmt.Errorf("insert order item %s: %w", sku, err)
	}
	return item, nil
}

func (t *OrderTransaction) LockOrder(ctx context.Context, orderID int) (model.SalesOrder, error) {
	order, err := scanOrder(t.tx.QueryRow(ctx, `
		SELECT id, customer, status, total, created_at, cancelled_at
		FROM sales_orders
		WHERE id = $1
		FOR UPDATE
	`, orderID))
	if err != nil {
		return model.SalesOrder{}, fmt.Errorf("lock order: %w", err)
	}
	return order, nil
}

func (t *OrderTransaction) ListItemsBySKU(ctx context.Context, orderID int) ([]model.SalesOrderItem, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT id, order_id, sku, qty, unit_price
		FROM sales_order_items
		WHERE order_id = $1
		ORDER BY sku ASC
	`, orderID)
	return readOrderItems(rows, err)
}

func (t *OrderTransaction) RestoreStock(ctx context.Context, sku string, qty int) (int, error) {
	var id int
	err := t.tx.QueryRow(ctx, `
		UPDATE products
		SET stock = stock + $1
		WHERE sku = $2
		RETURNING id
	`, qty, sku).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("restore stock for %s: %w", sku, err)
	}
	return id, nil
}

func (t *OrderTransaction) MarkCancelled(ctx context.Context, orderID int) (string, *time.Time, error) {
	var status string
	var cancelledAt *time.Time
	err := t.tx.QueryRow(ctx, `
		UPDATE sales_orders
		SET status = 'CANCELLED', cancelled_at = now()
		WHERE id = $1
		RETURNING status, cancelled_at
	`, orderID).Scan(&status, &cancelledAt)
	if err != nil {
		return "", nil, fmt.Errorf("update order status: %w", err)
	}
	return status, cancelledAt, nil
}

func (r *OrderRepository) GetByID(ctx context.Context, orderID int) (model.SalesOrder, error) {
	order, err := scanOrder(r.pool.QueryRow(ctx, `
		SELECT id, customer, status, total, created_at, cancelled_at
		FROM sales_orders
		WHERE id = $1
	`, orderID))
	if err != nil {
		return model.SalesOrder{}, fmt.Errorf("query order: %w", err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, order_id, sku, qty, unit_price
		FROM sales_order_items
		WHERE order_id = $1
		ORDER BY id ASC
	`, orderID)
	order.Items, err = readOrderItems(rows, err)
	if err != nil {
		return model.SalesOrder{}, err
	}
	return order, nil
}

func scanOrder(row pgx.Row) (model.SalesOrder, error) {
	var order model.SalesOrder
	err := row.Scan(&order.ID, &order.Customer, &order.Status, &order.Total, &order.CreatedAt, &order.CancelledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.SalesOrder{}, ErrOrderNotFound
	}
	return order, err
}

func readOrderItems(rows pgx.Rows, err error) ([]model.SalesOrderItem, error) {
	if err != nil {
		return nil, fmt.Errorf("query order items: %w", err)
	}
	defer rows.Close()
	items := make([]model.SalesOrderItem, 0)
	for rows.Next() {
		var item model.SalesOrderItem
		if err := rows.Scan(&item.ID, &item.OrderID, &item.SKU, &item.Qty, &item.UnitPrice); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate order items: %w", err)
	}
	return items, nil
}

func (r *OrderRepository) List(ctx context.Context) (model.OrderListResponse, error) {
	rows, err := r.pool.Query(ctx, `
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
