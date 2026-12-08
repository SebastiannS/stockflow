package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"stockflow-backend/internal/model"
	"stockflow-backend/internal/service"
)

// StockHandler exposes HTTP endpoints for stock adjustments and movement history.
type StockHandler struct {
	svc *service.StockService
}

// NewStockHandler creates a new StockHandler.
func NewStockHandler(svc *service.StockService) *StockHandler {
	return &StockHandler{svc: svc}
}

// Adjust handles POST /api/products/{id}/stock.
func (h *StockHandler) Adjust(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid product id")
		return
	}

	var req model.AdjustStockRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
		return
	}

	res, err := h.svc.Adjust(r.Context(), id, req)
	if err != nil {
		var insuff *service.InsufficientStockError
		switch {
		case errors.Is(err, service.ErrValidation):
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		case errors.Is(err, service.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
		case errors.As(err, &insuff):
			avail := insuff.Available
			writeJSON(w, http.StatusConflict, model.ErrorResponse{
				Error: model.ErrorDetail{
					Code:      "INSUFFICIENT_STOCK",
					Message:   insuff.Error(),
					Available: &avail,
				},
			})
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to adjust stock")
		}
		return
	}

	writeJSON(w, http.StatusOK, res)
}

// ListMovements handles GET /api/products/{id}/movements.
func (h *StockHandler) ListMovements(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid product id")
		return
	}

	res, err := h.svc.ListMovements(r.Context(), id)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list stock movements")
		return
	}

	writeJSON(w, http.StatusOK, res)
}
