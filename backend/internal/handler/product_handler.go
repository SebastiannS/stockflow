package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"stockflow-backend/internal/model"
	"stockflow-backend/internal/service"
)

// ProductHandler exposes HTTP endpoints for managing products.
type ProductHandler struct {
	svc *service.ProductService
}

// NewProductHandler creates a new ProductHandler.
func NewProductHandler(svc *service.ProductService) *ProductHandler {
	return &ProductHandler{svc: svc}
}

// List handles GET /api/products?search=&page=&limit=.
func (h *ProductHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	search := q.Get("search")

	page := 1
	if rawPage := q.Get("page"); rawPage != "" {
		if parsed, err := strconv.Atoi(rawPage); err == nil && parsed > 0 {
			page = parsed
		}
	}

	limit := 20
	if rawLimit := q.Get("limit"); rawLimit != "" {
		if parsed, err := strconv.Atoi(rawLimit); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	res, err := h.svc.List(r.Context(), search, page, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list products")
		return
	}

	writeJSON(w, http.StatusOK, res)
}

// Create handles POST /api/products.
func (h *ProductHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req model.CreateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
		return
	}

	product, err := h.svc.Create(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrValidation):
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		case errors.Is(err, service.ErrDuplicateSKU):
			writeError(w, http.StatusConflict, "DUPLICATE_SKU", "sku already exists")
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create product")
		}
		return
	}

	writeJSON(w, http.StatusCreated, product)
}

// Update handles PUT /api/products/{id}.
func (h *ProductHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid product id")
		return
	}

	var req model.UpdateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
		return
	}

	product, err := h.svc.Update(r.Context(), id, req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrValidation):
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		case errors.Is(err, service.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
		case errors.Is(err, service.ErrDuplicateSKU):
			writeError(w, http.StatusConflict, "DUPLICATE_SKU", "sku already exists")
		case errors.Is(err, service.ErrSKUUsedInOrder):
			writeError(w, http.StatusConflict, "SKU_USED_IN_ORDER", "SKU cannot be changed because it is already used in a sales order.")
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update product")
		}
		return
	}

	writeJSON(w, http.StatusOK, product)
}

// Delete handles DELETE /api/products/{id}.
func (h *ProductHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid product id")
		return
	}

	err := h.svc.Delete(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
		case errors.Is(err, service.ErrProductHasHistory):
			writeError(w, http.StatusConflict, "PRODUCT_HAS_HISTORY", "cannot delete product with movement history")
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete product")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
