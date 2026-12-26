package handler

import (
	"net/http"

	"github.com/ZamiFaiz24/pos-backend-go/internal/apperror"
	"github.com/ZamiFaiz24/pos-backend-go/internal/auth"
	"github.com/ZamiFaiz24/pos-backend-go/internal/dto"
	"github.com/ZamiFaiz24/pos-backend-go/internal/model"
	"github.com/ZamiFaiz24/pos-backend-go/internal/money"
	"github.com/ZamiFaiz24/pos-backend-go/internal/service"
)

type SaleHandler struct {
	svc *service.SaleService
}

func NewSaleHandler(svc *service.SaleService) *SaleHandler {
	return &SaleHandler{svc: svc}
}

func toSaleResponse(s model.Sale) dto.SaleResponse {
	items := make([]dto.SaleItemResponse, 0, len(s.Items))
	for _, it := range s.Items {
		items = append(items, dto.SaleItemResponse{
			ProductID:   it.ProductID,
			Quantity:    it.Quantity,
			PriceAtSale: money.FormatCents(it.PriceAtSaleCents),
			Subtotal:    money.FormatCents(it.SubtotalCents),
		})
	}
	return dto.SaleResponse{
		ID:          s.ID,
		UserID:      s.UserID,
		TotalAmount: money.FormatCents(s.TotalCents),
		Status:      s.Status,
		Items:       items,
		CreatedAt:   s.CreatedAt,
	}
}

func (h *SaleHandler) Create(w http.ResponseWriter, r *http.Request) {
	ident, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, apperror.ErrUnauthenticated)
		return
	}

	var req dto.SaleRequest
	if err := decodeAndValidate(r, &req); err != nil {
		writeError(w, err)
		return
	}

	lines := make([]service.SaleLine, 0, len(req.Items))
	for _, it := range req.Items {
		lines = append(lines, service.SaleLine{ProductID: it.ProductID, Quantity: it.Quantity})
	}

	sale, err := h.svc.CreateSale(r.Context(), ident.User.ID, lines)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"message": "Sale created successfully.",
		"data":    toSaleResponse(sale),
	})
}