package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"stockflow-backend/internal/db"
	"stockflow-backend/internal/handler"
	"stockflow-backend/internal/repository"
	"stockflow-backend/internal/service"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://stockflow:stockflow_password@localhost:5432/stockflow?sslmode=disable"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, databaseURL)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer pool.Close()

	log.Println("connected to PostgreSQL")

	productRepo := repository.NewProductRepository(pool)
	productSvc := service.NewProductService(productRepo)
	productHandler := handler.NewProductHandler(productSvc)
	stockSvc := service.NewStockService(repository.NewStockRepository(pool), productRepo)
	stockHandler := handler.NewStockHandler(stockSvc)
	orderSvc := service.NewOrderService(repository.NewOrderRepository(pool))
	orderHandler := handler.NewOrderHandler(orderSvc)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/products", productHandler.List)
	mux.HandleFunc("POST /api/products", productHandler.Create)
	mux.HandleFunc("PUT /api/products/{id}", productHandler.Update)
	mux.HandleFunc("DELETE /api/products/{id}", productHandler.Delete)
	mux.HandleFunc("POST /api/products/{id}/stock", stockHandler.Adjust)
	mux.HandleFunc("GET /api/products/{id}/movements", stockHandler.ListMovements)
	mux.HandleFunc("GET /api/orders", orderHandler.List)
	mux.HandleFunc("GET /api/reports/daily-sales", orderHandler.DailySales)
	mux.HandleFunc("POST /api/orders", orderHandler.Create)
	mux.HandleFunc("POST /api/orders/{id}/cancel", orderHandler.Cancel)
	mux.HandleFunc("GET /api/orders/{id}", orderHandler.GetByID)

	addr := ":" + port
	log.Printf("server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
