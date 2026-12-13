package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"stockflow-backend/internal/db"
	"stockflow-backend/internal/model"
	"stockflow-backend/internal/repository"
	"stockflow-backend/internal/service"
)

func TestProductUpdate_SKUUsedInOrder(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://stockflow:stockflow_password@localhost:5432/stockflow?sslmode=disable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := db.NewPool(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	t.Cleanup(pool.Close)

	products := service.NewProductService(repository.NewProductRepository(pool))
	orders := service.NewOrderService(repository.NewOrderRepository(pool))
	sku := fmt.Sprintf("TEST-SKU-UPDATE-%d", time.Now().UnixNano())
	price, stock, qty := 10000, 5, 2
	product, err := products.Create(ctx, model.CreateProductRequest{
		SKU: sku, Name: "Original product", Price: &price, Stock: &stock,
	})
	if err != nil {
		t.Fatalf("create test product: %v", err)
	}
	t.Cleanup(func() {
		_, err := pool.Exec(context.Background(), "DELETE FROM products WHERE id = $1", product.ID)
		if err != nil {
			t.Errorf("clean up test product: %v", err)
		}
	})

	order, err := orders.Create(ctx, model.CreateOrderRequest{
		Customer: sku,
		Items:    []model.OrderItemRequest{{SKU: sku, Qty: &qty}},
	})
	if err != nil {
		t.Fatalf("create test order: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		if _, err := pool.Exec(cleanupCtx, "DELETE FROM sales_order_items WHERE order_id = $1", order.ID); err != nil {
			t.Errorf("clean up test order items: %v", err)
		}
		if _, err := pool.Exec(cleanupCtx, "DELETE FROM sales_orders WHERE id = $1", order.ID); err != nil {
			t.Errorf("clean up test order: %v", err)
		}
		if _, err := pool.Exec(cleanupCtx, "DELETE FROM stock_movements WHERE product_id = $1", product.ID); err != nil {
			t.Errorf("clean up test movements: %v", err)
		}
	})

	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/products/{id}", NewProductHandler(products).Update)
	update := func(sku, name string, price int) *httptest.ResponseRecorder {
		body := fmt.Sprintf("{\"sku\":%q,\"name\":%q,\"price\":%d}", sku, name, price)
		req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/products/%d", product.ID), strings.NewReader(body))
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res
	}

	conflict := update(sku+"-NEW", "Rejected name", 20000)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", conflict.Code, conflict.Body)
	}
	var response model.ErrorResponse
	if err := json.Unmarshal(conflict.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode conflict response: %v", err)
	}
	if response.Error.Code != "SKU_USED_IN_ORDER" {
		t.Fatalf("expected SKU_USED_IN_ORDER, got %+v", response.Error)
	}
	list, err := products.List(ctx, sku, 1, 10)
	if err != nil {
		t.Fatalf("read product after conflict: %v", err)
	}
	if len(list.Data) != 1 || list.Data[0].SKU != sku || list.Data[0].Name != product.Name || list.Data[0].Price != price {
		t.Fatalf("rejected update changed product: %+v", list.Data)
	}

	success := update(sku, "Edited name", 15000)
	if success.Code != http.StatusOK {
		t.Fatalf("expected 200 with the same SKU, got %d: %s", success.Code, success.Body)
	}
	var updated model.Product
	if err := json.Unmarshal(success.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode updated product: %v", err)
	}
	if updated.SKU != sku || updated.Name != "Edited name" || updated.Price != 15000 || updated.Stock != stock-qty {
		t.Fatalf("unexpected updated product: %+v", updated)
	}
}
