package service

import (
	"context"
	"time"

	"stockflow-backend/internal/model"
)

var salesTimeZone = time.FixedZone("WIB", 7*60*60)

func (s *OrderService) DailySales(ctx context.Context, date string) (model.DailySalesReport, error) {
	start, err := time.ParseInLocation(time.DateOnly, date, salesTimeZone)
	if err != nil || start.Year() < 1 || start.Format(time.DateOnly) != date {
		return model.DailySalesReport{}, &ValidationError{Message: "date must be a valid YYYY-MM-DD value"}
	}
	report, err := s.repo.DailySales(ctx, start, start.AddDate(0, 0, 1))
	if err != nil {
		return model.DailySalesReport{}, err
	}
	report.Date = date
	return report, nil
}
