import { useCallback, useEffect, useState } from 'react';
import { apiClient } from './api/client';
import { OrdersPage } from './components/OrdersPage';
import { ProductsPage } from './components/ProductsPage';
import { SummaryCards } from './components/SummaryCards';
import type { Product } from './types/api';

type ActiveTab = 'products' | 'orders';

function App() {
  const [activeTab, setActiveTab] = useState<ActiveTab>('products');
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
        <div>
          <h1>StockFlow</h1>
          <span className="subtitle">Inventory &amp; Sales Mini ERP</span>
        </div>

        <nav className="tabs">
          <button
            type="button"
            className={activeTab === 'products' ? 'btn-filter active' : 'btn-filter'}
            onClick={() => setActiveTab('products')}
          >
            Products
          </button>
          <button
            type="button"
            className={activeTab === 'orders' ? 'btn-filter active' : 'btn-filter'}
            onClick={() => setActiveTab('orders')}
          >
            Orders &amp; Create Order
          </button>
        </nav>
      </header>

      <main className="app-main">
        <SummaryCards products={summaryProducts} refreshTrigger={refreshTrigger} />
        {activeTab === 'products' ? (
          <ProductsPage refreshTrigger={refreshTrigger} onMutated={handleMutated} />
        ) : (
          <OrdersPage
            products={summaryProducts}
            refreshTrigger={refreshTrigger}
            onMutated={handleMutated}
          />
        )}
      </main>
    </div>
  );
}

export default App;
