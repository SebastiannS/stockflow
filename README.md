# StockFlow

Mini inventory & sales order app using Go, PostgreSQL, and React + TypeScript.

## Prerequisites

- Docker Desktop
- Node.js (v18+) and npm

## How to Run

### 1. Start PostgreSQL and Go Backend

From the root folder (`stockflow/`):

```bash
docker compose up -d --build
```

This brings up PostgreSQL (`5432`) with `backend/migrations/001_schema.sql` and `002_seed.sql` applied (14 products + 2 sample orders), and starts the Go API on port `8080`.

Quick check:

```bash
curl http://localhost:8080/api/health
```

### 2. Start React Frontend

In another terminal:

```bash
cd frontend
npm install
npm run dev
```

Open `http://localhost:5173`. Vite proxies `/api` requests to `http://localhost:8080`.

## Running Tests

Backend tests (with race detector):

```bash
docker compose exec backend go test -v -race ./...
```

Frontend unit tests and typecheck build:

```bash
cd frontend
npm test
npm run build
```

## API curl Examples

List / search products:

```bash
curl "http://localhost:8080/api/products?search=keyboard&page=1&limit=20"
```

Create a product:

```bash
curl -X POST http://localhost:8080/api/products \
  -H "Content-Type: application/json" \
  -d '{"sku":"SKU-015","name":"USB Microphone","price":350000,"stock":10,"is_active":true}'
```

Adjust stock (`in` or `out`):

```bash
curl -X POST http://localhost:8080/api/products/1/stock \
  -H "Content-Type: application/json" \
  -d '{"type":"in","qty":5,"note":"Restock"}'
```

Get movement history:

```bash
curl http://localhost:8080/api/products/1/movements
```

Create a sales order:

```bash
curl -X POST http://localhost:8080/api/orders \
  -H "Content-Type: application/json" \
  -d '{"customer":"Toko Maju Jaya","items":[{"sku":"SKU-001","qty":2},{"sku":"SKU-009","qty":1}]}'
```

Get order detail:

```bash
curl http://localhost:8080/api/orders/1
```

Cancel an order:

```bash
curl -X POST http://localhost:8080/api/orders/1/cancel
```

## Design Decisions

- **`last_movement_at`:** Computed via `LEFT JOIN stock_movements` + `MAX(sm.created_at)` in `GET /api/products` instead of storing an extra column on `products`, so it never goes out of sync with `stock_movements`.
- **Order concurrency & atomicity:** `POST /api/orders` runs inside one DB transaction, sorts SKUs before `SELECT ... FOR UPDATE` to avoid deadlocks, and guards stock decrements with `UPDATE products SET stock = stock - $1 WHERE id = $2 AND stock >= $1` alongside the schema `CHECK (stock >= 0)`.
- **Prices & totals:** Stored as integer IDR (`INTEGER`) and computed server-side from `products.price`.
- **Frontend setup:** Uses Vite's `/api` proxy in `vite.config.ts` instead of CORS headers on the backend during local dev. All `fetch` calls and error parsing live in `frontend/src/api/client.ts`.

## What I Would Improve Next

- Add `Idempotency-Key` support on `POST /api/orders` to handle retries safely.
- Add a frontend container to `docker-compose.yml` so everything runs with one command.
- Add UI pagination for products/orders and a daily sales report endpoint.
- Add HTTP handler tests using `httptest`.

## Time Spent

Roughly 6 hours total across setup, Go API + concurrency tests, React UI + Vitest, and testing.