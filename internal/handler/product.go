package handler

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/ZamiFaiz24/pos-backend-go/internal/apperror"
	"github.com/ZamiFaiz24/pos-backend-go/internal/dto"
	"github.com/ZamiFaiz24/pos-backend-go/internal/model"
	"github.com/ZamiFaiz24/pos-backend-go/internal/money"
	"github.com/ZamiFaiz24/pos-backend-go/internal/repository"
)

type ProductHandler struct {
	repo *repository.ProductRepo
}

func NewProductHandler(repo *repository.ProductRepo) *ProductHandler {
	return &ProductHandler{repo: repo}
}

func toProductResponse(p model.Product) dto.ProductResponse {
	res := dto.ProductResponse{
		ID:        p.ID,
		SKU:       p.SKU,
		Name:      p.Name,
		Price:     money.FormatCents(p.PriceCents),
		Stock:     p.Stock,
		Category:  dto.CategoryRef{ID: p.CategoryID, Name: p.CategoryName},
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
	if p.SupplierID != nil && p.SupplierName != nil {
		res.Supplier = &dto.SupplierRef{ID: *p.SupplierID, Name: *p.SupplierName}
	}
	return res
}

// parseProductInput converts the request into repository input and checks what
// validation tags cannot express: price format and stock presence on create.
func parseProductInput(req dto.ProductRequest, isCreate bool) (repository.ProductInput, error) {
	priceCents, err := money.ParseCents(req.Price)
	if err != nil {
		return repository.ProductInput{}, &apperror.ValidationError{
			Message: "The given data was invalid.",
			Errors:  map[string][]string{"price": {"The price format is invalid."}},
		}
	}

	in := repository.ProductInput{
		CategoryID: req.CategoryID,
		SupplierID: req.SupplierID,
		SKU:        req.SKU,
		Name:       req.Name,
		PriceCents: priceCents,
	}

	if isCreate {
		if req.Stock == nil {
			return repository.ProductInput{}, &apperror.ValidationError{
				Message: "The given data was invalid.",
				Errors:  map[string][]string{"stock": {"The stock field is required."}},
			}
		}
		if *req.Stock < 0 {
			return repository.ProductInput{}, &apperror.ValidationError{
				Message: "The given data was invalid.",
				Errors:  map[string][]string{"stock": {"The stock must be at least 0."}},
			}
		}
		in.Stock = *req.Stock
	}
	return in, nil
}

func intQuery(q url.Values, key string, def int) int {
	v, err := strconv.Atoi(q.Get(key))
	if err != nil {
		return def
	}
	return v
}

func optionalInt64(q url.Values, key string) *int64 {
	v, err := strconv.ParseInt(q.Get(key), 10, 64)
	if err != nil {
		return nil
	}
	return &v
}

func (h *ProductHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	page := intQuery(q, "page", 1)
	perPage := intQuery(q, "per_page", 10)
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 10
	}
	if perPage > 100 {
		perPage = 100
	}

	items, total, err := h.repo.List(r.Context(), repository.ProductFilter{
		Search:     q.Get("search"),
		CategoryID: optionalInt64(q, "category_id"),
		SupplierID: optionalInt64(q, "supplier_id"),
		Page:       page,
		PerPage:    perPage,
	})
	if err != nil {
		writeError(w, err)
		return
	}

	out := make([]dto.ProductResponse, 0, len(items))
	for _, p := range items {
		out = append(out, toProductResponse(p))
	}

	lastPage := (total + int64(perPage) - 1) / int64(perPage)
	if lastPage < 1 {
		lastPage = 1
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": out,
		"meta": map[string]any{
			"current_page": page,
			"per_page":     perPage,
			"total":        total,
			"last_page":    lastPage,
		},
	})
}

func (h *ProductHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, apperror.ErrNotFound)
		return
	}

	p, err := h.repo.Get(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": toProductResponse(p)})
}

func (h *ProductHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req dto.ProductRequest
	if err := decodeAndValidate(r, &req); err != nil {
		writeError(w, err)
		return
	}

	in, err := parseProductInput(req, true)
	if err != nil {
		writeError(w, err)
		return
	}

	p, err := h.repo.Create(r.Context(), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"message": "Product created successfully.",
		"data":    toProductResponse(p),
	})
}

func (h *ProductHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, apperror.ErrNotFound)
		return
	}

	var req dto.ProductRequest
	if err := decodeAndValidate(r, &req); err != nil {
		writeError(w, err)
		return
	}

	in, err := parseProductInput(req, false)
	if err != nil {
		writeError(w, err)
		return
	}

	p, err := h.repo.Update(r.Context(), id, in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "Product updated successfully.",
		"data":    toProductResponse(p),
	})
}

func (h *ProductHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, apperror.ErrNotFound)
		return
	}

	if err := h.repo.Delete(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Product deleted successfully."})
}