import { useCallback, useEffect, useState } from 'react';
import { apiClient } from './api/client';
import { ProductsPage } from './components/ProductsPage';
import { SummaryCards } from './components/SummaryCards';
import type { Product } from './types/api';

function App() {
  const [summaryProducts, setSummaryProducts] = useState<Product[]>([]);
  const [refreshTrigger, setRefreshTrigger] = useState<number>(0);

  const loadSummary = useCallback(async () => {
    try {
      const res = await apiClient.listProducts({ page: 1, limit: 100 });
      setSummaryProducts(res.data);
    } catch {
      // Summary silently skips if backend is unreachable; ProductsPage shows the retryable error.
    }
  }, []);

  useEffect(() => {
    void loadSummary();
  }, [loadSummary, refreshTrigger]);

  const handleMutated = () => {
    setRefreshTrigger((prev) => prev + 1);
  };

  return (
    <div className="app-shell">
      <header className="app-header">
        <h1>StockFlow</h1>
        <span className="subtitle">Inventory &amp; Sales Mini ERP</span>
      </header>

      <main className="app-main">
        <SummaryCards products={summaryProducts} />
        <ProductsPage refreshTrigger={refreshTrigger} onMutated={handleMutated} />
      </main>
    </div>
  );
}

export default App;
