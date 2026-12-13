import { useCallback, useEffect, useState } from 'react';
import { ApiError, apiClient } from '../api/client';
import type { Product, SalesOrder } from '../types/api';
import { formatRelativeTime, formatRupiah } from '../utils/format';
import { CreateOrderPanel } from './CreateOrderPanel';
import { TableSkeletonRows } from './TableSkeletonRows';

interface OrdersPageProps {
  products: Product[];
  refreshTrigger: number;
  onMutated: () => void;
}

export function OrdersPage({ products, refreshTrigger, onMutated }: OrdersPageProps) {
  const [orders, setOrders] = useState<SalesOrder[]>([]);
  const [loading, setLoading] = useState<boolean>(true);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const [selectedOrder, setSelectedOrder] = useState<SalesOrder | null>(null);
  const [detailLoading, setDetailLoading] = useState<boolean>(false);
  const [detailError, setDetailError] = useState<string | null>(null);
  const [cancelling, setCancelling] = useState<boolean>(false);

  const fetchOrders = useCallback(async () => {
    setLoading(true);
    setErrorMsg(null);
    try {
      const res = await apiClient.listOrders();
      setOrders(res.data);
    } catch (err) {
      if (err instanceof ApiError) {
        setErrorMsg(`${err.code}: ${err.message}`);
      } else {
        setErrorMsg('Failed to load orders.');
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void fetchOrders();
  }, [fetchOrders, refreshTrigger]);

  const handleOpenDetail = async (orderId: number) => {
    setDetailLoading(true);
    setDetailError(null);
    try {
      const fullOrder = await apiClient.getOrder(orderId);
      setSelectedOrder(fullOrder);
    } catch (err) {
      if (err instanceof ApiError) {
        setDetailError(`${err.code}: ${err.message}`);
      } else {
        setDetailError('Failed to load order details.');
      }
    } finally {
      setDetailLoading(false);
    }
  };

  const handleCancelOrder = async (order: SalesOrder) => {
    if (!window.confirm(`Cancel Order #${order.id} for ${order.customer} and restore stock?`)) {
      return;
    }
    setCancelling(true);
    setDetailError(null);
    try {
      const updated = await apiClient.cancelOrder(order.id);
      setSelectedOrder(updated);
      onMutated();
    } catch (err) {
      if (err instanceof ApiError) {
        setDetailError(`${err.code}: ${err.message}`);
      } else {
        setDetailError('Failed to cancel order.');
      }
    } finally {
      setCancelling(false);
    }
  };

  return (
    <div>
      <CreateOrderPanel
        products={products}
        onOrderCreated={(order) => {
          setSelectedOrder(order);
          onMutated();
        }}
      />

      <section className="panel">
        <div className="panel-header">
          <h2>Sales Orders</h2>
        </div>

        <div className="visually-hidden" role="status">
          {loading ? "Loading orders…" : ""}
        </div>
        {!loading && errorMsg ? (
          <div className="alert-error">
            <span>{errorMsg}</span>
            <button type="button" onClick={() => void fetchOrders()}>
              Retry
            </button>
          </div>
        ) : !loading && orders.length === 0 ? (
          <div className="state-box">No sales orders yet.</div>
        ) : (
          <div className="table-wrap">
            <table aria-busy={loading}>
              <thead>
                <tr>
                  <th>ID</th>
                  <th>Customer</th>
                  <th>Status</th>
                  <th>Total</th>
                  <th>Created</th>
                  <th>Actions</th>
                </tr>
              </thead>
              <tbody>
                {loading ? <TableSkeletonRows columns={6} /> : orders.map((o) => (
                  <tr key={o.id}>
                    <td>#{o.id}</td>
                    <td>{o.customer}</td>
                    <td>
                      <span
                        className={
                          o.status === 'CREATED' ? 'badge badge-active' : 'badge badge-inactive'
                        }
                      >
                        {o.status}
                      </span>
                    </td>
                    <td>{formatRupiah(o.total)}</td>
                    <td>{formatRelativeTime(o.created_at)}</td>
                    <td>
                      <button type="button" onClick={() => void handleOpenDetail(o.id)}>
                        View Detail
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {(selectedOrder || detailLoading || detailError) && (
        <div className="modal-backdrop">
          <div className="modal-box">
            {detailLoading ? (
              <div className="state-box">Loading order detail...</div>
            ) : selectedOrder ? (
              <>
                <h3>
                  Order #{selectedOrder.id} —{' '}
                  <span
                    className={
                      selectedOrder.status === 'CREATED'
                        ? 'badge badge-active'
                        : 'badge badge-inactive'
                    }
                  >
                    {selectedOrder.status}
                  </span>
                </h3>
                <p className="subtitle">
                  Customer: <strong>{selectedOrder.customer}</strong> | Total:{' '}
                  <strong>{formatRupiah(selectedOrder.total)}</strong>
                </p>

                {detailError && <div className="alert-error">{detailError}</div>}

                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>SKU</th>
                        <th>Qty</th>
                        <th>Unit Price</th>
                        <th>Subtotal</th>
                      </tr>
                    </thead>
                    <tbody>
                      {selectedOrder.items.map((item) => (
                        <tr key={item.id}>
                          <td>
                            <code>{item.sku}</code>
                          </td>
                          <td>{item.qty}</td>
                          <td>{formatRupiah(item.unit_price)}</td>
                          <td>{formatRupiah(item.qty * item.unit_price)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>

                <div className="modal-actions">
                  {selectedOrder.status === 'CREATED' && (
                    <button
                      type="button"
                      className="btn-danger"
                      disabled={cancelling}
                      onClick={() => void handleCancelOrder(selectedOrder)}
                    >
                      {cancelling ? 'Cancelling...' : 'Cancel Order'}
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => {
                      setSelectedOrder(null);
                      setDetailError(null);
                    }}
                    disabled={cancelling}
                  >
                    Close
                  </button>
                </div>
              </>
            ) : (
              <>
                {detailError && <div className="alert-error">{detailError}</div>}
                <div className="modal-actions">
                  <button type="button" onClick={() => setDetailError(null)}>
                    Close
                  </button>
                </div>
              </>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
