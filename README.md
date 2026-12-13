# StockFlow

Mini inventory & sales order app using Go, PostgreSQL, and React + TypeScript.

## How to Run

With Docker Desktop open, run from the root folder:

```bash
docker compose up -d --build --wait
```

Open http://localhost:3000 for StockFlow. Compose starts React via Nginx, the Go API on port 8080, and PostgreSQL on port 5432. Nginx sends browser requests under /api to the backend service. On the first start with a fresh database volume, PostgreSQL runs the SQL in backend/migrations and loads 14 products and 2 sample orders.

```bash
curl http://localhost:3000/api/health
```

Use `docker compose ps` to check that PostgreSQL, the API, and the frontend
are healthy. Use `docker compose down` to stop the local stack and keep the
database volume.

If your database volume was created before Idempotency-Key support, apply migration 003 to that database once:

```bash
docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U stockflow -d stockflow -f /docker-entrypoint-initdb.d/003_order_idempotency.sql
```

### Frontend development with Vite

For hot reload, use Node.js 22.12+ and npm. Start the dependencies, then the local frontend:

```bash
docker compose up -d --build --wait postgres backend
cd frontend
npm ci
npm run dev
```

Open http://localhost:5173 or the address printed by Vite. The Vite /api proxy forwards requests to localhost:8080.

## Running Tests

Run backend integration tests against a local test database with the migrations
applied. The tests create and remove test records. With the Compose development
stack running, use:

```bash
docker compose exec backend go test -v -race ./...
```

To check only the product SKU edit regression:

```bash
docker compose exec backend go test -v ./internal/handler -run TestProductUpdate_SKUUsedInOrder -count=1
```

Frontend unit tests and typecheck build:

```bash
cd frontend
npm ci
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

Update a product. Editing the name or price with the existing SKU is allowed.
Changing a SKU referenced by a sales order returns `409 SKU_USED_IN_ORDER` and
leaves the product unchanged. Attempting to use another product's SKU returns
`409 DUPLICATE_SKU`.

```bash
curl -X PUT http://localhost:8080/api/products/2 \
  -H "Content-Type: application/json" \
  -d '{"sku":"SKU-002","name":"Mouse Wireless M2","price":190000}'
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

For safe retries, include an `Idempotency-Key` header on the first
`POST /api/orders` request and reuse that key with the same order data on retry.
The API returns the original successful result. Reusing the key with different
valid order data returns `409 IDEMPOTENCY_KEY_CONFLICT`. Use a new key for a new
order. The web form currently submits without a key.

Cancel an order:

```bash
curl -X POST http://localhost:8080/api/orders/1/cancel
```

Get daily sales using a calendar date in WIB. The dashboard uses this endpoint
to show the order count and sales total for orders that have not been cancelled.

```bash
curl "http://localhost:3000/api/reports/daily-sales?date=2026-12-13"
```

## Design Decisions

- **Backend layers:** Handlers handle HTTP input and responses. Services validate business rules and coordinate transactional work. Repositories execute SQL using the shared database pool. Transaction helpers commit successful work or roll back on error.
- **`last_movement_at`:** Computed via `LEFT JOIN stock_movements` + `MAX(sm.created_at)` in `GET /api/products` instead of storing an extra column on `products`, so it never goes out of sync with `stock_movements`.
- **Order concurrency & atomicity:** `POST /api/orders` runs inside one DB transaction, sorts SKUs before `SELECT ... FOR UPDATE` to avoid deadlocks, and guards stock decrements with `UPDATE products SET stock = stock - $1 WHERE id = $2 AND stock >= $1` alongside the schema `CHECK (stock >= 0)`.
- **Prices & totals:** Stored as integer IDR (`INTEGER`) and computed server-side from `products.price`.
- **Frontend setup:** Uses Vite's `/api` proxy in `vite.config.ts` instead of CORS headers on the backend during local dev. All `fetch` calls and error parsing live in `frontend/src/api/client.ts`.

## What I Would Improve Next

- Add UI pagination for products and orders.
- Add HTTP handler tests using `httptest`.

## Time Spent

Roughly 6 hours for the initial submission across setup, API, frontend, and testing. The estimate excludes subsequent review and revisions.
