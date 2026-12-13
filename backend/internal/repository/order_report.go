package repository

import (
	"context"
	"fmt"
	"time"

	"stockflow-backend/internal/model"
)

func (r *OrderRepository) DailySales(ctx context.Context, start, end time.Time) (model.DailySalesReport, error) {
	var report model.DailySalesReport
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*), COALESCE(SUM(total), 0)
		FROM sales_orders
		WHERE status = 'CREATED' AND created_at >= $1 AND created_at < $2
	`, start, end).Scan(&report.OrderCount, &report.TotalSales)
	if err != nil {
		return model.DailySalesReport{}, fmt.Errorf("query daily sales: %w", err)
	}
	return report, nil
}
