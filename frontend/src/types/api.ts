export interface ApiErrorDetail {
  code: string;
  message?: string;
  sku?: string;
  available?: number;
}

export interface ApiErrorEnvelope {
  error: ApiErrorDetail;
}

export interface Product {
  id: number;
  sku: string;
  name: string;
  price: number;
  stock: number;
  is_active: boolean;
  created_at: string;
  last_movement_at: string | null;
}

export interface ProductListResponse {
  data: Product[];
  page: number;
  limit: number;
  total: number;
}

export interface CreateProductInput {
  sku: string;
  name: string;
  price: number;
  stock?: number;
  is_active?: boolean;
}

export interface UpdateProductInput {
  sku: string;
  name: string;
  price: number;
  is_active: boolean;
}

export type StockMovementType = 'in' | 'out';

export interface StockMovement {
  id: number;
  product_id: number;
  type: StockMovementType;
  qty: number;
  note: string;
  created_at: string;
}

export interface AdjustStockInput {
  type: StockMovementType;
  qty: number;
  note: string;
}

export interface AdjustStockResponse {
  product: Product;
  movement: StockMovement;
}

export interface StockMovementListResponse {
  data: StockMovement[];
}

export type OrderStatus = 'CREATED' | 'CANCELLED';

export interface OrderItemInput {
  sku: string;
  qty: number;
}

export interface CreateOrderInput {
  customer: string;
  items: OrderItemInput[];
}

export interface SalesOrderItem {
  id: number;
  order_id: number;
  sku: string;
  qty: number;
  unit_price: number;
}

export interface SalesOrder {
  id: number;
  customer: string;
  status: OrderStatus;
  total: number;
  created_at: string;
  cancelled_at: string | null;
  items: SalesOrderItem[];
}

export interface OrderListResponse {
  data: SalesOrder[];
}

export interface DailySalesReport {
  date: string;
  order_count: number;
  total_sales: number;
}
