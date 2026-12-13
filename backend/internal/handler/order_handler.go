package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"stockflow-backend/internal/model"
	"stockflow-backend/internal/service"
)

// OrderHandler exposes HTTP endpoints for sales orders.
type OrderHandler struct {
	svc *service.OrderService
}

// NewOrderHandler creates a new OrderHandler.
func NewOrderHandler(svc *service.OrderService) *OrderHandler {
	return &OrderHandler{svc: svc}
}

// List handles GET /api/orders.
func (h *OrderHandler) List(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list orders")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// Create handles POST /api/orders.
func (h *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
		return
	}

	order, err := h.svc.CreateWithIdempotency(r.Context(), req, r.Header.Get("Idempotency-Key"))
	if err != nil {
		var insuff *service.InsufficientStockError
		switch {
		case errors.Is(err, service.ErrValidation):
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		case errors.Is(err, service.ErrIdempotencyConflict):
			writeError(w, http.StatusConflict, "IDEMPOTENCY_KEY_CONFLICT", err.Error())
		case errors.As(err, &insuff):
			avail := insuff.Available
			writeJSON(w, http.StatusConflict, model.ErrorResponse{
				Error: model.ErrorDetail{
					Code:      "INSUFFICIENT_STOCK",
					Message:   insuff.Error(),
					SKU:       insuff.SKU,
					Available: &avail,
				},
			})
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create order")
		}
		return
	}

	writeJSON(w, http.StatusCreated, order)
}

// Cancel handles POST /api/orders/{id}/cancel.
func (h *OrderHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid order id")
		return
	}

	order, err := h.svc.Cancel(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "order not found")
		case errors.Is(err, service.ErrOrderAlreadyCancelled):
			writeError(w, http.StatusConflict, "ORDER_ALREADY_CANCELLED", "order is already cancelled")
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to cancel order")
		}
		return
	}

	writeJSON(w, http.StatusOK, order)
}

// GetByID handles GET /api/orders/{id}.
func (h *OrderHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid order id")
		return
	}

	order, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "order not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get order")
		return
	}

	writeJSON(w, http.StatusOK, order)
}

func (h *OrderHandler) DailySales(w http.ResponseWriter, r *http.Request) {
	report, err := h.svc.DailySales(r.Context(), r.URL.Query().Get("date"))
	if errors.Is(err, service.ErrValidation) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load daily sales")
		return
	}
	writeJSON(w, http.StatusOK, report)
}
