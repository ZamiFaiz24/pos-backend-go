package handler

import (
	"net/http"

	"github.com/ZamiFaiz24/pos-backend-go/internal/apperror"
	"github.com/ZamiFaiz24/pos-backend-go/internal/dto"
	"github.com/ZamiFaiz24/pos-backend-go/internal/model"
	"github.com/ZamiFaiz24/pos-backend-go/internal/repository"
)

type SupplierHandler struct {
	repo *repository.SupplierRepo
}

func NewSupplierHandler(repo *repository.SupplierRepo) *SupplierHandler {
	return &SupplierHandler{repo: repo}
}

func toSupplierResponse(s model.Supplier) dto.SupplierResponse {
	return dto.SupplierResponse{
		ID: s.ID, Name: s.Name, ContactInfo: s.ContactInfo,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

func (h *SupplierHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}

	out := make([]dto.SupplierResponse, 0, len(items))
	for _, s := range items {
		out = append(out, toSupplierResponse(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *SupplierHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, apperror.ErrNotFound)
		return
	}

	s, err := h.repo.Get(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": toSupplierResponse(s)})
}

func (h *SupplierHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req dto.SupplierRequest
	if err := decodeAndValidate(r, &req); err != nil {
		writeError(w, err)
		return
	}

	s, err := h.repo.Create(r.Context(), req.Name, req.ContactInfo)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"message": "Supplier created successfully.",
		"data":    toSupplierResponse(s),
	})
}

func (h *SupplierHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, apperror.ErrNotFound)
		return
	}

	var req dto.SupplierRequest
	if err := decodeAndValidate(r, &req); err != nil {
		writeError(w, err)
		return
	}

	s, err := h.repo.Update(r.Context(), id, req.Name, req.ContactInfo)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "Supplier updated successfully.",
		"data":    toSupplierResponse(s),
	})
}

func (h *SupplierHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, apperror.ErrNotFound)
		return
	}

	if err := h.repo.Delete(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Supplier deleted successfully."})
}