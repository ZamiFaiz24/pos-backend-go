package service

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ZamiFaiz24/pos-backend-go/internal/apperror"
	"github.com/ZamiFaiz24/pos-backend-go/internal/model"
	"github.com/ZamiFaiz24/pos-backend-go/internal/repository"
)

type SaleService struct {
	pool  *pgxpool.Pool
	sales *repository.SaleRepo
}

func NewSaleService(pool *pgxpool.Pool, sales *repository.SaleRepo) *SaleService {
	return &SaleService{pool: pool, sales: sales}
}

type SaleLine struct {
	ProductID int64
	Quantity  int64
}

// CreateSale records a sale in one transaction. Either every line is saved and
// stock is reduced, or nothing is saved at all (BR-02).
func (s *SaleService) CreateSale(ctx context.Context, userID int64, lines []SaleLine) (model.Sale, error) {
	if len(lines) == 0 {
		return model.Sale{}, apperror.ErrEmptySale
	}
	if err := checkDuplicateProducts(lines); err != nil {
		return model.Sale{}, err
	}

	// Lock in ascending product_id order. Sales that touch the same products
	// always acquire locks in the same order, which avoids deadlocks.
	ordered := make([]SaleLine, len(lines))
	copy(ordered, lines)
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].ProductID < ordered[j].ProductID
	})

	var sale model.Sale
	err := repository.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		saleID, createdAt, err := s.sales.InsertSale(ctx, tx, userID)
		if err != nil {
			return err
		}
		sale = model.Sale{ID: saleID, UserID: userID, Status: "completed", CreatedAt: createdAt}

		for _, line := range ordered {
			product, err := s.sales.LockProduct(ctx, tx, line.ProductID)
			if errors.Is(err, apperror.ErrNotFound) {
				return productNotFound()
			}
			if err != nil {
				return err
			}
			if product.Stock < line.Quantity {
				return &apperror.InsufficientStockError{Product: product.Name}
			}

			item := model.SaleItem{
				ProductID:        product.ID,
				Quantity:         line.Quantity,
				PriceAtSaleCents: product.PriceCents, // snapshot (BR-05)
				SubtotalCents:    product.PriceCents * line.Quantity,
			}
			if err := s.sales.InsertItem(ctx, tx, saleID, item); err != nil {
				return err
			}
			if err := s.sales.DecrementStock(ctx, tx, product.ID, line.Quantity); err != nil {
				return err
			}
			reason := fmt.Sprintf("Sale #%d", saleID)
			if err := s.sales.InsertMovement(ctx, tx, product.ID, line.Quantity, reason, userID); err != nil {
				return err
			}

			sale.Items = append(sale.Items, item)
			sale.TotalCents += item.SubtotalCents
		}

		return s.sales.UpdateTotal(ctx, tx, saleID, sale.TotalCents)
	})
	if err != nil {
		return model.Sale{}, err
	}
	return sale, nil
}

func checkDuplicateProducts(lines []SaleLine) error {
	seen := make(map[int64]bool, len(lines))
	for _, l := range lines {
		if seen[l.ProductID] {
			return &apperror.ValidationError{
				Message: "The given data was invalid.",
				Errors: map[string][]string{
					"items": {"Each product may appear only once per sale."},
				},
			}
		}
		seen[l.ProductID] = true
	}
	return nil
}

func productNotFound() error {
	return &apperror.ValidationError{
		Message: "The given data was invalid.",
		Errors: map[string][]string{
			"product_id": {"The selected product_id is invalid."},
		},
	}
}