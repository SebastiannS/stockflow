import { useState, type FormEvent } from 'react';
import { ApiError, apiClient } from '../api/client';
import type { OrderItemInput, Product, SalesOrder } from '../types/api';
import { formatRupiah } from '../utils/format';
import { validateOrderInput } from '../utils/validation';

interface CreateOrderPanelProps {
  products: Product[];
  onOrderCreated: (order: SalesOrder) => void;
}

interface DraftItemRow {
  sku: string;
  qtyText: string;
}

export function CreateOrderPanel({ products, onOrderCreated }: CreateOrderPanelProps) {
  const defaultSku = products[0]?.sku ?? '';
  const [customer, setCustomer] = useState<string>('');
  const [rows, setRows] = useState<DraftItemRow[]>([{ sku: defaultSku, qtyText: '1' }]);
  const [submitting, setSubmitting] = useState<boolean>(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [failedSku, setFailedSku] = useState<string | null>(null);
  const [createdOrder, setCreatedOrder] = useState<SalesOrder | null>(null);

  const handleAddRow = () => {
    setRows((prev) => [...prev, { sku: defaultSku, qtyText: '1' }]);
  };

  const handleRemoveRow = (index: number) => {
    setRows((prev) => prev.filter((_, i) => i !== index));
  };

  const handleRowChange = (index: number, field: keyof DraftItemRow, value: string) => {
    setRows((prev) =>
      prev.map((row, i) => (i === index ? { ...row, [field]: value } : row)),
    );
    if (field === 'sku' || field === 'qtyText') {
      setFailedSku(null);
    }
  };

  const handleSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setErrorMsg(null);
    setFailedSku(null);
    setCreatedOrder(null);

    const items: OrderItemInput[] = rows.map((r) => ({
      sku: r.sku,
      qty: Number(r.qtyText),
    }));

    const validationErr = validateOrderInput(customer, items);
    if (validationErr) {
      setErrorMsg(validationErr);
      return;
    }

    setSubmitting(true);
    try {
      const order = await apiClient.createOrder({
        customer: customer.trim(),
        items,
      });
      setCreatedOrder(order);
      setCustomer('');
      setRows([{ sku: defaultSku, qtyText: '1' }]);
      onOrderCreated(order);
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.code === 'INSUFFICIENT_STOCK' && err.sku) {
          setFailedSku(err.sku);
          setErrorMsg(
            `INSUFFICIENT_STOCK on ${err.sku}: available stock is ${err.available ?? 0}. No stock was deducted.`,
          );
        } else {
          setErrorMsg(`${err.code}: ${err.message}`);
        }
      } else {
        setErrorMsg('Failed to create order.');
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <section className="panel">
      <div className="panel-header">
        <h2>Create Sales Order</h2>
      </div>

      {errorMsg && <div className="alert-error">{errorMsg}</div>}

      {createdOrder && (
        <div className="alert-success">
          <strong>
            Order #{createdOrder.id} created ({createdOrder.status})
          </strong>{' '}
          — Customer: {createdOrder.customer} — Server Total:{' '}
          <strong>{formatRupiah(createdOrder.total)}</strong>
        </div>
      )}

      <form onSubmit={handleSubmit} className="form-stack">
        <label>
          Customer Name
          <input
            type="text"
            value={customer}
            onChange={(e) => setCustomer(e.target.value)}
            placeholder="e.g. Toko Maju Jaya"
            disabled={submitting}
          />
        </label>

        <div>
          <div className="order-items-header">
            <span>Order Items</span>
            <button type="button" onClick={handleAddRow} disabled={submitting}>
              + Add Item
            </button>
          </div>

          <div className="order-items-list">
            {rows.map((row, index) => {
              const isHighlighted = failedSku !== null && row.sku === failedSku;
              return (
                <div
                  key={index}
                  className={isHighlighted ? 'order-item-row row-highlight-error' : 'order-item-row'}
                >
                  <select
                    value={row.sku}
                    onChange={(e) => handleRowChange(index, 'sku', e.target.value)}
                    disabled={submitting}
                  >
                    <option value="">-- Select SKU --</option>
                    {products.map((p) => (
                      <option key={p.id} value={p.sku}>
                        {p.sku} — {p.name} (Stock: {p.stock}, {formatRupiah(p.price)})
                      </option>
                    ))}
                  </select>

                  <input
                    type="number"
                    min={1}
                    step={1}
                    className="qty-input"
                    value={row.qtyText}
                    onChange={(e) => handleRowChange(index, 'qtyText', e.target.value)}
                    disabled={submitting}
                  />

                  <button
                    type="button"
                    className="btn-danger"
                    onClick={() => handleRemoveRow(index)}
                    disabled={submitting || rows.length <= 1}
                  >
                    Remove
                  </button>
                </div>
              );
            })}
          </div>
        </div>

        <div className="modal-actions">
          <button type="submit" className="btn-primary" disabled={submitting}>
            {submitting ? 'Creating Order...' : 'Create Order'}
          </button>
        </div>
      </form>
    </section>
  );
}
