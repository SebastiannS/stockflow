package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow-backend/internal/db"
	"stockflow-backend/internal/model"
	"stockflow-backend/internal/repository"
)

func openTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://stockflow:stockflow_password@localhost:5432/stockflow?sslmode=disable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, databaseURL)
	if err != nil {
		t.Fatalf("failed to connect to test database: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
	})
	return pool
}

func createTempProduct(t *testing.T, pool *pgxpool.Pool, prefix string, stock int) model.Product {
	t.Helper()
	svc := NewProductService(repository.NewProductRepository(pool))
	sku := fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	price := 10000
	p, err := svc.Create(context.Background(), model.CreateProductRequest{
		SKU:   sku,
		Name:  "Test " + sku,
		Price: &price,
		Stock: &stock,
	})
	if err != nil {
		t.Fatalf("create temp product %s: %v", sku, err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM sales_order_items WHERE sku = $1`, p.SKU)
		_, _ = pool.Exec(ctx, `DELETE FROM stock_movements WHERE product_id = $1`, p.ID)
		_, _ = pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, p.ID)
	})
	return p
}

func TestStockAdjust_InsufficientStockRejectedWithNothingWritten(t *testing.T) {
	pool := openTestPool(t)
	prod := createTempProduct(t, pool, "TEST-INSUFF", 5)
	stockSvc := NewStockService(repository.NewStockRepository(pool), repository.NewProductRepository(pool))

	qty := 10
	_, err := stockSvc.Adjust(context.Background(), prod.ID, model.AdjustStockRequest{
		Type: "out",
		Qty:  &qty,
		Note: "overdraw test",
	})

	var insuff *InsufficientStockError
	if !errors.As(err, &insuff) {
		t.Fatalf("expected InsufficientStockError, got %v", err)
	}
	if insuff.Available != 5 {
		t.Fatalf("expected available=5, got %d", insuff.Available)
	}

	var currentStock int
	if err := pool.QueryRow(context.Background(), `SELECT stock FROM products WHERE id = $1`, prod.ID).Scan(&currentStock); err != nil {
		t.Fatalf("query stock: %v", err)
	}
	if currentStock != 5 {
		t.Fatalf("expected stock unchanged at 5, got %d", currentStock)
	}

	var movementCount int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM stock_movements WHERE product_id = $1`, prod.ID).Scan(&movementCount); err != nil {
		t.Fatalf("query movements: %v", err)
	}
	if movementCount != 0 {
		t.Fatalf("expected 0 stock_movements written, got %d", movementCount)
	}
}

func TestStockAdjust_HappyPathWritesMovementAndUpdatesStock(t *testing.T) {
	pool := openTestPool(t)
	prod := createTempProduct(t, pool, "TEST-HAPPY", 5)
	stockSvc := NewStockService(repository.NewStockRepository(pool), repository.NewProductRepository(pool))

	qty := 7
	res, err := stockSvc.Adjust(context.Background(), prod.ID, model.AdjustStockRequest{
		Type: "in",
		Qty:  &qty,
		Note: "restock delivery",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Product.Stock != 12 {
		t.Fatalf("expected updated stock=12, got %d", res.Product.Stock)
	}
	if res.Movement.Type != "in" || res.Movement.Qty != 7 {
		t.Fatalf("unexpected movement: %+v", res.Movement)
	}

	var movementCount int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM stock_movements WHERE product_id = $1`, prod.ID).Scan(&movementCount); err != nil {
		t.Fatalf("query movements: %v", err)
	}
	if movementCount != 1 {
		t.Fatalf("expected 1 stock_movement written, got %d", movementCount)
	}

	history, err := stockSvc.ListMovements(context.Background(), prod.ID)
	if err != nil {
		t.Fatalf("list movements: %v", err)
	}
	if len(history.Data) != 1 || history.Data[0].ID != res.Movement.ID || history.Data[0].Note != "restock delivery" {
		t.Fatalf("unexpected stock history: %+v", history)
	}
}

func TestOrderCreate_AtomicRollbackOnInsufficientItem(t *testing.T) {
	pool := openTestPool(t)
	prodA := createTempProduct(t, pool, "TEST-ORD-A", 10)
	prodB := createTempProduct(t, pool, "TEST-ORD-B", 1)
	orderSvc := NewOrderService(repository.NewOrderRepository(pool))

	qtyA := 3
	qtyB := 5
	_, err := orderSvc.Create(context.Background(), model.CreateOrderRequest{
		Customer: "Test Atomic",
		Items: []model.OrderItemRequest{
			{SKU: prodA.SKU, Qty: &qtyA},
			{SKU: prodB.SKU, Qty: &qtyB},
		},
	})

	var insuff *InsufficientStockError
	if !errors.As(err, &insuff) {
		t.Fatalf("expected InsufficientStockError, got %v", err)
	}
	if insuff.SKU != prodB.SKU || insuff.Available != 1 {
		t.Fatalf("expected sku=%s available=1, got sku=%s available=%d", prodB.SKU, insuff.SKU, insuff.Available)
	}

	var stockA int
	if err := pool.QueryRow(context.Background(), `SELECT stock FROM products WHERE id = $1`, prodA.ID).Scan(&stockA); err != nil {
		t.Fatalf("query prodA stock: %v", err)
	}
	if stockA != 10 {
		t.Fatalf("expected prodA stock rolled back to 10, got %d", stockA)
	}
}

func TestOrderCreate_ConcurrentOrdersNeverGoNegative(t *testing.T) {
	pool := openTestPool(t)
	prod := createTempProduct(t, pool, "TEST-CONC", 5)
	orderSvc := NewOrderService(repository.NewOrderRepository(pool))

	const workers = 10
	var (
		wg        sync.WaitGroup
		succeeded atomic.Int32
		rejected  atomic.Int32
		mu        sync.Mutex
		orderIDs  []int
	)

	t.Cleanup(func() {
		ctx := context.Background()
		for _, oid := range orderIDs {
			_, _ = pool.Exec(ctx, `DELETE FROM sales_order_items WHERE order_id = $1`, oid)
			_, _ = pool.Exec(ctx, `DELETE FROM sales_orders WHERE id = $1`, oid)
		}
	})

	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			qty := 2
			ord, err := orderSvc.Create(context.Background(), model.CreateOrderRequest{
				Customer: fmt.Sprintf("Buyer-%d", idx),
				Items:    []model.OrderItemRequest{{SKU: prod.SKU, Qty: &qty}},
			})
			if err == nil {
				succeeded.Add(1)
				mu.Lock()
				orderIDs = append(orderIDs, ord.ID)
				mu.Unlock()
				return
			}
			var insuff *InsufficientStockError
			if errors.As(err, &insuff) {
				rejected.Add(1)
				return
			}
			t.Errorf("unexpected error from worker %d: %v", idx, err)
		}(i)
	}
	wg.Wait()

	if succeeded.Load() != 2 || rejected.Load() != 8 {
		t.Fatalf("expected 2 succeeded and 8 rejected, got succeeded=%d rejected=%d", succeeded.Load(), rejected.Load())
	}

	var finalStock int
	if err := pool.QueryRow(context.Background(), `SELECT stock FROM products WHERE id = $1`, prod.ID).Scan(&finalStock); err != nil {
		t.Fatalf("query final stock: %v", err)
	}
	if finalStock != 1 {
		t.Fatalf("expected final stock=1 (never negative), got %d", finalStock)
	}
}

func TestProductService_ListCreateAndUpdate(t *testing.T) {
	pool := openTestPool(t)
	product := createTempProduct(t, pool, "TEST-PRODUCT", 5)
	svc := NewProductService(repository.NewProductRepository(pool))
	ctx := context.Background()

	list, err := svc.List(ctx, strings.ToLower(product.SKU), 1, 1)
	if err != nil {
		t.Fatalf("search products: %v", err)
	}
	if list.Page != 1 || list.Limit != 1 || list.Total != 1 || len(list.Data) != 1 || list.Data[0].ID != product.ID {
		t.Fatalf("unexpected search result: %+v", list)
	}

	price := 12000
	_, err = svc.Create(ctx, model.CreateProductRequest{SKU: product.SKU, Name: product.Name, Price: &price})
	if !errors.Is(err, ErrDuplicateSKU) {
		t.Fatalf("expected duplicate SKU error, got %v", err)
	}

	inactive := false
	updated, err := svc.Update(ctx, product.ID, model.UpdateProductRequest{
		SKU: product.SKU, Name: "Updated product", Price: &price, IsActive: &inactive,
	})
	if err != nil {
		t.Fatalf("update product: %v", err)
	}
	if updated.Name != "Updated product" || updated.Price != price || updated.Stock != 5 || updated.IsActive {
		t.Fatalf("unexpected updated product: %+v", updated)
	}

	updated, err = svc.Update(ctx, product.ID, model.UpdateProductRequest{
		SKU: product.SKU, Name: "Updated again", Price: &price,
	})
	if err != nil {
		t.Fatalf("update product without active status: %v", err)
	}
	if updated.IsActive {
		t.Fatal("update without active status must keep the product inactive")
	}

	_, err = svc.Update(ctx, 0, model.UpdateProductRequest{SKU: product.SKU, Name: product.Name, Price: &price})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found error, got %v", err)
	}
}

func TestOrderCreate_RollsBackWhenMovementInsertFails(t *testing.T) {
	pool := openTestPool(t)
	product := createTempProduct(t, pool, "TEST-ORDER-ROLLBACK", 5)
	ctx := context.Background()

	// Shadow stock_movements only on this test pool's connections.
	config := pool.Config()
	config.MaxConns = 1
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `
			CREATE TEMP TABLE stock_movements (
				product_id INTEGER,
				type TEXT CONSTRAINT test_reject_out_movement CHECK (type <> 'out'),
				qty INTEGER,
				note TEXT
			)
		`)
		return err
	}
	failingPool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("create test pool: %v", err)
	}
	t.Cleanup(failingPool.Close)

	svc := NewOrderService(repository.NewOrderRepository(failingPool))
	qty := 2
	_, err = svc.Create(ctx, model.CreateOrderRequest{
		Customer: product.SKU,
		Items:    []model.OrderItemRequest{{SKU: product.SKU, Qty: &qty}},
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "test_reject_out_movement" {
		t.Fatalf("expected injected movement insert error, got %v", err)
	}

	var stock, orderCount, itemCount int
	err = pool.QueryRow(ctx, `
		SELECT stock,
			(SELECT COUNT(*) FROM sales_orders WHERE customer = $1),
			(SELECT COUNT(*) FROM sales_order_items WHERE sku = $1)
		FROM products WHERE id = $2
	`, product.SKU, product.ID).Scan(&stock, &orderCount, &itemCount)
	if err != nil {
		t.Fatalf("verify rollback: %v", err)
	}
	if stock != 5 || orderCount != 0 || itemCount != 0 {
		t.Fatalf("expected no partial write: stock=%d orders=%d items=%d", stock, orderCount, itemCount)
	}
	var movementCount int
	if err := failingPool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE product_id = $1`, product.ID).Scan(&movementCount); err != nil {
		t.Fatalf("verify no movement was written: %v", err)
	}
	if movementCount != 0 {
		t.Fatalf("expected no movement, got %d", movementCount)
	}
}

func TestOrderCancel_ConcurrentRequestsRestoreStockOnce(t *testing.T) {
	pool := openTestPool(t)
	product := createTempProduct(t, pool, "TEST-ORDER-CANCEL", 5)
	svc := NewOrderService(repository.NewOrderRepository(pool))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	qty := 2
	order, err := svc.Create(ctx, model.CreateOrderRequest{
		Customer: "Test concurrent cancellation",
		Items:    []model.OrderItemRequest{{SKU: product.SKU, Qty: &qty}},
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM sales_order_items WHERE order_id = $1`, order.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM sales_orders WHERE id = $1`, order.ID)
	})

	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			_, err := svc.Cancel(ctx, order.ID)
			results <- err
		}()
	}
	var success, alreadyCancelled int
	for i := 0; i < 2; i++ {
		switch err := <-results; {
		case err == nil:
			success++
		case errors.Is(err, ErrOrderAlreadyCancelled):
			alreadyCancelled++
		default:
			t.Fatalf("unexpected cancellation result: %v", err)
		}
	}
	if success != 1 || alreadyCancelled != 1 {
		t.Fatalf("expected one success and one conflict, got %d and %d", success, alreadyCancelled)
	}

	detail, err := svc.GetByID(ctx, order.ID)
	if err != nil {
		t.Fatalf("read order after cancellation: %v", err)
	}
	if detail.Status != "CANCELLED" || detail.CancelledAt == nil || len(detail.Items) != 1 || detail.Items[0].SKU != product.SKU {
		t.Fatalf("unexpected cancelled order: %+v", detail)
	}

	var stock, restoredMovements int
	err = pool.QueryRow(ctx, `
		SELECT stock,
			(SELECT COUNT(*) FROM stock_movements WHERE product_id = $1 AND type = 'in')
		FROM products WHERE id = $1
	`, product.ID).Scan(&stock, &restoredMovements)
	if err != nil {
		t.Fatalf("check stock and movements after cancellation: %v", err)
	}
	if stock != 5 || restoredMovements != 1 {
		t.Fatalf("expected stock restored once: stock=%d movements=%d", stock, restoredMovements)
	}
}

func TestOrderIdempotency_ConcurrentReplay(t *testing.T) {
	pool := openTestPool(t)
	product := createTempProduct(t, pool, "TEST-IDEMPOTENCY", 5)
	svc := NewOrderService(repository.NewOrderRepository(pool))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	key := product.SKU
	customer := product.SKU
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM order_idempotency WHERE idempotency_key = $1`, key)
		_, _ = pool.Exec(ctx, `DELETE FROM sales_order_items WHERE sku = $1`, product.SKU)
		_, _ = pool.Exec(ctx, `DELETE FROM sales_orders WHERE customer = $1`, customer)
	})
	qty := 3
	req := model.CreateOrderRequest{Customer: customer, Items: []model.OrderItemRequest{{SKU: product.SKU, Qty: &qty}}}

	type submitResult struct {
		order model.SalesOrder
		err   error
	}
	results := make(chan submitResult, 2)
	start := make(chan struct{})
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			order, err := svc.CreateWithIdempotency(ctx, req, key)
			results <- submitResult{order, err}
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first.err != nil || second.err != nil {
		t.Fatalf("expected both calls to succeed: %v, %v", first.err, second.err)
	}
	if first.order.ID == 0 || first.order.ID != second.order.ID || len(second.order.Items) != 1 {
		t.Fatalf("expected replay of the order: %+v, %+v", first.order, second.order)
	}

	differentQty := 1
	_, err := svc.CreateWithIdempotency(ctx, model.CreateOrderRequest{
		Customer: customer, Items: []model.OrderItemRequest{{SKU: product.SKU, Qty: &differentQty}},
	}, key)
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict, got %v", err)
	}

	var stock, orderCount, movementCount int
	err = pool.QueryRow(ctx, `
		SELECT stock,
			(SELECT COUNT(*) FROM sales_orders WHERE customer = $2),
			(SELECT COUNT(*) FROM stock_movements WHERE product_id = $1 AND type = 'out')
		FROM products WHERE id = $1
	`, product.ID, customer).Scan(&stock, &orderCount, &movementCount)
	if err != nil {
		t.Fatalf("check order side effects: %v", err)
	}
	if stock != 2 || orderCount != 1 || movementCount != 1 {
		t.Fatalf("expected one order and one stock change: stock=%d orders=%d movements=%d", stock, orderCount, movementCount)
	}

	if _, err := svc.Cancel(ctx, first.order.ID); err != nil {
		t.Fatalf("cancel original order: %v", err)
	}
	replayed, err := svc.CreateWithIdempotency(ctx, req, key)
	if err != nil || replayed.ID != first.order.ID || replayed.Status != "CREATED" {
		t.Fatalf("expected original creation response after cancellation, got %+v, %v", replayed, err)
	}
}

func TestOrderIdempotency_FailedAttemptCanRetry(t *testing.T) {
	pool := openTestPool(t)
	product := createTempProduct(t, pool, "TEST-IDEMPOTENCY-RETRY", 1)
	svc := NewOrderService(repository.NewOrderRepository(pool))
	ctx := context.Background()
	key := product.SKU
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM order_idempotency WHERE idempotency_key = $1`, key)
		_, _ = pool.Exec(ctx, `DELETE FROM sales_order_items WHERE sku = $1`, product.SKU)
		_, _ = pool.Exec(ctx, `DELETE FROM sales_orders WHERE customer = $1`, product.SKU)
	})

	qty := 2
	req := model.CreateOrderRequest{Customer: product.SKU, Items: []model.OrderItemRequest{{SKU: product.SKU, Qty: &qty}}}
	_, err := svc.CreateWithIdempotency(ctx, req, key)
	if !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("expected insufficient stock, got %v", err)
	}

	restock := 2
	stockSvc := NewStockService(repository.NewStockRepository(pool), repository.NewProductRepository(pool))
	if _, err := stockSvc.Adjust(ctx, product.ID, model.AdjustStockRequest{Type: "in", Qty: &restock}); err != nil {
		t.Fatalf("restock for retry: %v", err)
	}
	order, err := svc.CreateWithIdempotency(ctx, req, key)
	if err != nil || order.ID == 0 {
		t.Fatalf("expected retry to create the order, got %+v, %v", order, err)
	}
}

func TestDailySales_WIBBoundariesAndCancelledOrders(t *testing.T) {
	pool := openTestPool(t)
	config := pool.Config()
	config.MaxConns = 1
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `
			CREATE TEMP TABLE sales_orders (status TEXT, total INTEGER, created_at TIMESTAMPTZ);
			INSERT INTO sales_orders (status, total, created_at) VALUES
				('CREATED', 100, '2026-12-12 16:59:59+00'),
				('CREATED', 200, '2026-12-12 17:00:00+00'),
				('CREATED', 300, '2026-12-13 16:59:59+00'),
				('CANCELLED', 400, '2026-12-13 12:00:00+00'),
				('CREATED', 500, '2026-12-13 17:00:00+00')
		`)
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	reportPool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("create report test pool: %v", err)
	}
	t.Cleanup(reportPool.Close)
	svc := NewOrderService(repository.NewOrderRepository(reportPool))
	report, err := svc.DailySales(ctx, "2026-12-13")
	if err != nil {
		t.Fatalf("daily sales: %v", err)
	}
	if report.Date != "2026-12-13" || report.OrderCount != 2 || report.TotalSales != 500 {
		t.Fatalf("unexpected daily sales: %+v", report)
	}

	empty, err := svc.DailySales(ctx, "2026-12-15")
	if err != nil || empty.OrderCount != 0 || empty.TotalSales != 0 {
		t.Fatalf("expected an empty date, got %+v, %v", empty, err)
	}
	if _, err := svc.DailySales(ctx, "2026-02-30"); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected invalid date error, got %v", err)
	}
}
