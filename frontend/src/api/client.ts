import type {
  AdjustStockInput,
  AdjustStockResponse,
  ApiErrorDetail,
  ApiErrorEnvelope,
  CreateOrderInput,
  CreateProductInput,
  DailySalesReport,
  OrderListResponse,
  Product,
  ProductListResponse,
  SalesOrder,
  StockMovementListResponse,
  UpdateProductInput,
} from '../types/api';

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly sku?: string;
  readonly available?: number;

  constructor(status: number, detail: ApiErrorDetail) {
    super(detail.message ?? detail.code);
    this.name = 'ApiError';
    this.status = status;
    this.code = detail.code;
    this.sku = detail.sku;
    this.available = detail.available;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers: Record<string, string> = {};
  if (init?.body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }

  const res = await fetch(path, {
    ...init,
    headers: {
      ...headers,
      ...(init?.headers as Record<string, string> | undefined),
    },
  });

  if (!res.ok) {
    let detail: ApiErrorDetail = {
      code: 'HTTP_ERROR',
      message: `Request failed with status ${res.status}`,
    };
    try {
      const parsed = (await res.json()) as Partial<ApiErrorEnvelope>;
      if (parsed.error && typeof parsed.error.code === 'string') {
        detail = parsed.error;
      }
    } catch {
      // Keep fallback error detail if response body is not JSON.
    }
    throw new ApiError(res.status, detail);
  }

  if (res.status === 204) {
    return undefined as T;
  }

  return (await res.json()) as T;
}

export const apiClient = {
  listProducts(params?: { search?: string; page?: number; limit?: number }): Promise<ProductListResponse> {
    const query = new URLSearchParams();
    if (params?.search) query.set('search', params.search);
    if (params?.page) query.set('page', String(params.page));
    if (params?.limit) query.set('limit', String(params.limit));
    const qs = query.toString();
    return request<ProductListResponse>(qs ? `/api/products?${qs}` : '/api/products');
  },

  createProduct(input: CreateProductInput): Promise<Product> {
    return request<Product>('/api/products', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  },

  updateProduct(id: number, input: UpdateProductInput): Promise<Product> {
    return request<Product>(`/api/products/${id}`, {
      method: 'PUT',
      body: JSON.stringify(input),
    });
  },

  deleteProduct(id: number): Promise<void> {
    return request<void>(`/api/products/${id}`, {
      method: 'DELETE',
    });
  },

  adjustStock(productId: number, input: AdjustStockInput): Promise<AdjustStockResponse> {
    return request<AdjustStockResponse>(`/api/products/${productId}/stock`, {
      method: 'POST',
      body: JSON.stringify(input),
    });
  },

  listMovements(productId: number): Promise<StockMovementListResponse> {
    return request<StockMovementListResponse>(`/api/products/${productId}/movements`);
  },

  dailySales(date: string, signal?: AbortSignal): Promise<DailySalesReport> {
    const query = new URLSearchParams({ date });
    return request<DailySalesReport>(`/api/reports/daily-sales?${query}`, { signal });
  },

  listOrders(): Promise<OrderListResponse> {
    return request<OrderListResponse>('/api/orders');
  },

  getOrder(orderId: number): Promise<SalesOrder> {
    return request<SalesOrder>(`/api/orders/${orderId}`);
  },

  createOrder(input: CreateOrderInput): Promise<SalesOrder> {
    return request<SalesOrder>('/api/orders', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  },

  cancelOrder(orderId: number): Promise<SalesOrder> {
    return request<SalesOrder>(`/api/orders/${orderId}/cancel`, {
      method: 'POST',
    });
  },
};
