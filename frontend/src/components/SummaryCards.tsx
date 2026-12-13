import { DailySalesCard } from './DailySalesCard';
import type { Product } from '../types/api';
import { formatRupiah } from '../utils/format';

interface SummaryCardsProps {
  products: Product[];
  refreshTrigger: number;
}

export function SummaryCards({ products, refreshTrigger }: SummaryCardsProps) {
  const totalProducts = products.length;
  const activeProducts = products.filter((p) => p.is_active).length;
  const totalStockValue = products.reduce((sum, p) => sum + p.price * p.stock, 0);
  const lowStockCount = products.filter((p) => p.stock <= 10).length;

  return (
    <div className="summary-grid">
      <div className="summary-card">
        <div className="summary-label">Total Products</div>
        <div className="summary-value">{totalProducts}</div>
      </div>
      <div className="summary-card">
        <div className="summary-label">Active Products</div>
        <div className="summary-value">{activeProducts}</div>
      </div>
      <div className="summary-card">
        <div className="summary-label">Total Stock Value</div>
        <div className="summary-value">{formatRupiah(totalStockValue)}</div>
      </div>
      <div className="summary-card">
        <div className="summary-label">Low Stock (&le; 10)</div>
        <div className="summary-value">{lowStockCount}</div>
      </div>
      <DailySalesCard refreshTrigger={refreshTrigger} />
    </div>
  );
}
