import { useState, type FormEvent } from 'react';
import { ApiError, apiClient } from '../api/client';
import type { Product, StockMovementType } from '../types/api';
import { validatePositiveInt } from '../utils/validation';

interface AdjustStockModalProps {
  product: Product;
  onClose: () => void;
  onSaved: () => void;
}

export function AdjustStockModal({ product, onClose, onSaved }: AdjustStockModalProps) {
  const [direction, setDirection] = useState<StockMovementType>('in');
  const [qtyText, setQtyText] = useState<string>('1');
  const [note, setNote] = useState<string>('');
  const [saving, setSaving] = useState<boolean>(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const handleSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setErrorMsg(null);

    const qty = Number(qtyText);
    const validationErr = validatePositiveInt(qty);
    if (validationErr) {
      setErrorMsg(validationErr);
      return;
    }

    setSaving(true);
    try {
      await apiClient.adjustStock(product.id, {
        type: direction,
        qty,
        note: note.trim(),
      });
      onSaved();
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.code === 'INSUFFICIENT_STOCK' && err.available !== undefined) {
          setErrorMsg(
            `INSUFFICIENT_STOCK: Cannot remove ${qty} units — only ${err.available} available in stock.`,
          );
        } else {
          setErrorMsg(`${err.code}: ${err.message}`);
        }
      } else {
        setErrorMsg('Failed to adjust stock.');
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="modal-backdrop">
      <div className="modal-box">
        <h3>Adjust Stock — {product.sku}</h3>
        <p className="subtitle">
          {product.name} (Current stock: <strong>{product.stock}</strong>)
        </p>

        {errorMsg && <div className="alert-error">{errorMsg}</div>}

        <form onSubmit={handleSubmit} className="form-stack">
          <label>
            Direction
            <select
              value={direction}
              onChange={(e) => setDirection(e.target.value as StockMovementType)}
              disabled={saving}
            >
              <option value="in">Stock In (+)</option>
              <option value="out">Stock Out (-)</option>
            </select>
          </label>

          <label>
            Quantity (integer &gt; 0)
            <input
              type="number"
              min={1}
              step={1}
              value={qtyText}
              onChange={(e) => setQtyText(e.target.value)}
              disabled={saving}
            />
          </label>

          <label>
            Note
            <input
              type="text"
              value={note}
              onChange={(e) => setNote(e.target.value)}
              placeholder="e.g. Restock supplier / Damaged goods"
              disabled={saving}
            />
          </label>

          <div className="modal-actions">
            <button type="button" onClick={onClose} disabled={saving}>
              Cancel
            </button>
            <button type="submit" className="btn-primary" disabled={saving}>
              {saving ? 'Saving...' : 'Submit Adjustment'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
