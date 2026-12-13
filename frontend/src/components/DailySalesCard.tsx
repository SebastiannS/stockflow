import { useEffect, useState } from 'react';
import { apiClient } from '../api/client';
import type { DailySalesReport } from '../types/api';
import { formatRupiah } from '../utils/format';

function todayInJakarta(): string {
  const parts = new Intl.DateTimeFormat('en', {
    timeZone: 'Asia/Jakarta', year: 'numeric', month: '2-digit', day: '2-digit',
  }).formatToParts();
  return ['year', 'month', 'day'].map((type) => parts.find((part) => part.type === type)?.value).join('-');
}

type ReportResult = {
  date: string;
  refreshTrigger: number;
  report?: DailySalesReport;
};

export function DailySalesCard({ refreshTrigger }: { refreshTrigger: number }) {
  const [date, setDate] = useState(todayInJakarta);
  const [result, setResult] = useState<ReportResult>();
  const current = result?.date === date && result.refreshTrigger === refreshTrigger ? result : undefined;

  useEffect(() => {
    if (!date) return;
    const controller = new AbortController();
    void apiClient.dailySales(date, controller.signal).then(
      (report) => {
        if (!controller.signal.aborted) setResult({ date, refreshTrigger, report });
      },
      () => {
        if (!controller.signal.aborted) setResult({ date, refreshTrigger });
      },
    );
    return () => controller.abort();
  }, [date, refreshTrigger]);

  return (
    <div className="summary-card">
      <label className="summary-label">
        Daily Sales (WIB){' '}
        <input type="date" value={date} onChange={(event) => setDate(event.target.value)} />
      </label>
      <div aria-live="polite">
        {current?.report ? (
          <>
            <div className="summary-value">{formatRupiah(current.report.total_sales)}</div>
            <div className="summary-label">Orders: {current.report.order_count}</div>
          </>
        ) : (
          <div className="summary-label">
            {!date ? 'Select a date.' : current ? 'Could not load daily sales.' : 'Loading daily sales…'}
          </div>
        )}
      </div>
    </div>
  );
}
