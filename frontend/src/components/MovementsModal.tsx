import { useCallback, useEffect, useState } from 'react';
import { ApiError, apiClient } from '../api/client';
import type { Product, StockMovement } from '../types/api';
import { formatRelativeTime } from '../utils/format';

interface MovementsModalProps {
  product: Product;
  onClose: () => void;
}

export function MovementsModal({ product, onClose }: MovementsModalProps) {
  const [movements, setMovements] = useState<StockMovement[]>([]);
  const [loading, setLoading] = useState<boolean>(true);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const loadMovements = useCallback(async () => {
    setLoading(true);
    setErrorMsg(null);
    try {
      const res = await apiClient.listMovements(product.id);
      setMovements(res.data);
    } catch (err) {
      if (err instanceof ApiError) {
        setErrorMsg(`${err.code}: ${err.message}`);
      } else {
        setErrorMsg('Failed to load movement history.');
      }
    } finally {
      setLoading(false);
    }
  }, [product.id]);

  useEffect(() => {
    void loadMovements();
  }, [loadMovements]);

  return (
    <div className="modal-backdrop">
      <div className="modal-box">
        <h3>Stock History — {product.sku}</h3>
        <p className="subtitle">{product.name}</p>

        {loading ? (
          <div className="state-box">Loading history...</div>
        ) : errorMsg ? (
          <div className="alert-error">
            <span>{errorMsg}</span>
            <button type="button" onClick={() => void loadMovements()}>
              Retry
            </button>
          </div>
        ) : movements.length === 0 ? (
          <div className="state-box">No stock movements recorded yet.</div>
        ) : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Type</th>
                  <th>Qty</th>
                  <th>Note</th>
                  <th>When</th>
                </tr>
              </thead>
              <tbody>
                {movements.map((m) => (
                  <tr key={m.id}>
                    <td>
                      <span className={m.type === 'in' ? 'badge badge-active' : 'badge badge-inactive'}>
                        {m.type.toUpperCase()}
                      </span>
                    </td>
                    <td>{m.qty}</td>
                    <td>{m.note || '-'}</td>
                    <td>{formatRelativeTime(m.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        <div className="modal-actions">
          <button type="button" onClick={onClose}>
            Close
          </button>
        </div>
      </div>
    </div>
  );
}
