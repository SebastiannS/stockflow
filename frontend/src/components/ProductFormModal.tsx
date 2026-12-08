import { useState, type FormEvent } from 'react';
import { ApiError, apiClient } from '../api/client';
import type { Product } from '../types/api';
import { validateProductInput } from '../utils/validation';

interface ProductFormModalProps {
  product: Product | null;
  onClose: () => void;
  onSaved: () => void;
}

export function ProductFormModal({ product, onClose, onSaved }: ProductFormModalProps) {
  const isEdit = product !== null;
  const [sku, setSku] = useState<string>(product?.sku ?? '');
  const [name, setName] = useState<string>(product?.name ?? '');
  const [priceText, setPriceText] = useState<string>(product ? String(product.price) : '0');
  const [stockText, setStockText] = useState<string>(product ? String(product.stock) : '0');
  const [isActive, setIsActive] = useState<boolean>(product?.is_active ?? true);
  const [saving, setSaving] = useState<boolean>(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const handleSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setErrorMsg(null);

    const price = Number(priceText);
    const validationErr = validateProductInput({ sku, name, price });
    if (validationErr) {
      setErrorMsg(validationErr);
      return;
    }

    const stock = Number(stockText);
    if (!isEdit && (!Number.isInteger(stock) || stock < 0)) {
      setErrorMsg('Initial stock must be a whole number >= 0.');
      return;
    }

    setSaving(true);
    try {
      if (isEdit && product) {
        await apiClient.updateProduct(product.id, {
          sku: sku.trim(),
          name: name.trim(),
          price,
          is_active: isActive,
        });
      } else {
        await apiClient.createProduct({
          sku: sku.trim(),
          name: name.trim(),
          price,
          stock,
          is_active: isActive,
        });
      }
      onSaved();
    } catch (err) {
      if (err instanceof ApiError) {
        setErrorMsg(`${err.code}: ${err.message}`);
      } else {
        setErrorMsg('Failed to save product.');
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="modal-backdrop">
      <div className="modal-box">
        <h3>{isEdit ? `Edit Product #${product?.id}` : 'Add New Product'}</h3>

        {errorMsg && <div className="alert-error">{errorMsg}</div>}

        <form onSubmit={handleSubmit} className="form-stack">
          <label>
            SKU
            <input
              type="text"
              value={sku}
              onChange={(e) => setSku(e.target.value)}
              placeholder="e.g. SKU-015"
              disabled={saving}
            />
          </label>

          <label>
            Name
            <input
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Product name"
              disabled={saving}
            />
          </label>

          <label>
            Price (IDR, integer)
            <input
              type="number"
              min={0}
              step={1}
              value={priceText}
              onChange={(e) => setPriceText(e.target.value)}
              disabled={saving}
            />
          </label>

          {!isEdit && (
            <label>
              Initial Stock
              <input
                type="number"
                min={0}
                step={1}
                value={stockText}
                onChange={(e) => setStockText(e.target.value)}
                disabled={saving}
              />
            </label>
          )}

          <label className="checkbox-row">
            <input
              type="checkbox"
              checked={isActive}
              onChange={(e) => setIsActive(e.target.checked)}
              disabled={saving}
            />
            Active
          </label>

          <div className="modal-actions">
            <button type="button" onClick={onClose} disabled={saving}>
              Cancel
            </button>
            <button type="submit" className="btn-primary" disabled={saving}>
              {saving ? 'Saving...' : 'Save'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
