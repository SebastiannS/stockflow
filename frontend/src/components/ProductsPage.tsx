import { useCallback, useEffect, useState } from 'react';
import { ApiError, apiClient } from '../api/client';
import { useDebounce } from '../hooks/useDebounce';
import type { Product } from '../types/api';
import { formatRelativeTime, formatRupiah } from '../utils/format';
import { AdjustStockModal } from './AdjustStockModal';
import { MovementsModal } from './MovementsModal';
import { ProductFormModal } from './ProductFormModal';
import { TableSkeletonRows } from './TableSkeletonRows';

type ProductFilter = 'all' | 'active' | 'inactive' | 'low_stock';

interface ProductsPageProps {
  refreshTrigger: number;
  onMutated: () => void;
}

export function ProductsPage({ refreshTrigger, onMutated }: ProductsPageProps) {
  const [products, setProducts] = useState<Product[]>([]);
  const [loading, setLoading] = useState<boolean>(true);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const [searchText, setSearchText] = useState<string>('');
  const debouncedSearch = useDebounce(searchText, 300);
  const [filter, setFilter] = useState<ProductFilter>('all');

  const [modalOpen, setModalOpen] = useState<boolean>(false);
  const [editingProduct, setEditingProduct] = useState<Product | null>(null);
  const [adjustingProduct, setAdjustingProduct] = useState<Product | null>(null);
  const [historyProduct, setHistoryProduct] = useState<Product | null>(null);

  const fetchProducts = useCallback(async () => {
    setLoading(true);
    setErrorMsg(null);
    try {
      const res = await apiClient.listProducts({
        search: debouncedSearch,
        page: 1,
        limit: 100,
      });
      setProducts(res.data);
    } catch (err) {
      if (err instanceof ApiError) {
        setErrorMsg(`${err.code}: ${err.message}`);
      } else {
        setErrorMsg('Failed to load products from server.');
      }
    } finally {
      setLoading(false);
    }
  }, [debouncedSearch]);

  useEffect(() => {
    void fetchProducts();
  }, [fetchProducts, refreshTrigger]);

  const filteredProducts = products.filter((p) => {
    if (filter === 'active') return p.is_active;
    if (filter === 'inactive') return !p.is_active;
    if (filter === 'low_stock') return p.stock <= 10;
    return true;
  });

  const handleDelete = async (p: Product) => {
    setActionError(null);
    if (!window.confirm(`Delete product ${p.sku} (${p.name})?`)) {
      return;
    }
    try {
      await apiClient.deleteProduct(p.id);
      onMutated();
    } catch (err) {
      if (err instanceof ApiError) {
        setActionError(`Cannot delete ${p.sku} — ${err.code}: ${err.message}`);
      } else {
        setActionError(`Failed to delete ${p.sku}.`);
      }
    }
  };

  return (
    <section className="panel">
      <div className="panel-header">
        <h2>Products</h2>
        <button
          type="button"
          className="btn-primary"
          onClick={() => {
            setEditingProduct(null);
            setModalOpen(true);
          }}
        >
          + Add Product
        </button>
      </div>

      <div className="toolbar">
        <input
          type="search"
          className="search-input"
          placeholder="Search SKU or product name..."
          value={searchText}
          onChange={(e) => setSearchText(e.target.value)}
        />

        <div className="filter-group">
          {(['all', 'active', 'inactive', 'low_stock'] as const).map((key) => {
            const label =
              key === 'all'
                ? 'All'
                : key === 'active'
                  ? 'Active'
                  : key === 'inactive'
                    ? 'Inactive'
                    : 'Low stock (\u2264 10)';
            return (
              <button
                key={key}
                type="button"
                className={filter === key ? 'btn-filter active' : 'btn-filter'}
                onClick={() => setFilter(key)}
              >
                {label}
              </button>
            );
          })}
        </div>
      </div>

      {actionError && <div className="alert-error">{actionError}</div>}

      <div className="visually-hidden" role="status">
        {loading ? "Loading products…" : ""}
      </div>
      {!loading && errorMsg ? (
        <div className="alert-error">
          <div>{errorMsg}</div>
          <button type="button" onClick={() => void fetchProducts()}>
            Retry
          </button>
        </div>
      ) : !loading && filteredProducts.length === 0 ? (
        <div className="state-box">No products found matching your search/filter.</div>
      ) : (
        <div className="table-wrap">
          <table aria-busy={loading}>
            <thead>
              <tr>
                <th>SKU</th>
                <th>Name</th>
                <th>Price</th>
                <th>Stock</th>
                <th>Status</th>
                <th>Last Movement</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              {loading ? <TableSkeletonRows columns={7} /> : filteredProducts.map((p) => (
                <tr key={p.id}>
                  <td>
                    <code>{p.sku}</code>
                  </td>
                  <td>{p.name}</td>
                  <td>{formatRupiah(p.price)}</td>
                  <td className={p.stock <= 10 ? 'stock-low' : ''}>{p.stock}</td>
                  <td>
                    <span className={p.is_active ? 'badge badge-active' : 'badge badge-inactive'}>
                      {p.is_active ? 'Active' : 'Inactive'}
                    </span>
                  </td>
                  <td>{formatRelativeTime(p.last_movement_at)}</td>
                  <td className="actions-cell">
                    <button type="button" onClick={() => setAdjustingProduct(p)}>
                      Adjust Stock
                    </button>
                    <button type="button" onClick={() => setHistoryProduct(p)}>
                      History
                    </button>
                    <button
                      type="button"
                      onClick={() => {
                        setEditingProduct(p);
                        setModalOpen(true);
                      }}
                    >
                      Edit
                    </button>
                    <button type="button" className="btn-danger" onClick={() => void handleDelete(p)}>
                      Delete
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {modalOpen && (
        <ProductFormModal
          product={editingProduct}
          onClose={() => setModalOpen(false)}
          onSaved={() => {
            setModalOpen(false);
            onMutated();
          }}
        />
      )}

      {adjustingProduct && (
        <AdjustStockModal
          product={adjustingProduct}
          onClose={() => setAdjustingProduct(null)}
          onSaved={() => {
            setAdjustingProduct(null);
            onMutated();
          }}
        />
      )}

      {historyProduct && (
        <MovementsModal product={historyProduct} onClose={() => setHistoryProduct(null)} />
      )}
    </section>
  );
}
