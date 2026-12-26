package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ZamiFaiz24/pos-backend-go/internal/apperror"
	"github.com/ZamiFaiz24/pos-backend-go/internal/model"
)

// SaleRepo holds no state. Every method runs inside the transaction it receives.
type SaleRepo struct{}

func NewSaleRepo() *SaleRepo { return &SaleRepo{} }

func (r *SaleRepo) InsertSale(ctx context.Context, tx pgx.Tx, userID int64) (int64, time.Time, error) {
	var id int64
	var createdAt time.Time
	err := tx.QueryRow(ctx, `
		INSERT INTO sales (user_id) VALUES ($1)
		RETURNING id, created_at`, userID).Scan(&id, &createdAt)
	return id, createdAt, err
}

// LockProduct reads the product and locks its row until the transaction ends.
// Other sales that reach the same product wait here, so stock is read and
// reduced by one transaction at a time.
func (r *SaleRepo) LockProduct(ctx context.Context, tx pgx.Tx, id int64) (model.Product, error) {
	var p model.Product
	err := tx.QueryRow(ctx, `
		SELECT id, name, price_cents, stock
		FROM products WHERE id = $1
		FOR UPDATE`, id).
		Scan(&p.ID, &p.Name, &p.PriceCents, &p.Stock)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, apperror.ErrNotFound
	}
	return p, err
}

func (r *SaleRepo) InsertItem(ctx context.Context, tx pgx.Tx, saleID int64, it model.SaleItem) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO sale_items (sale_id, product_id, quantity, price_at_sale_cents, subtotal_cents)
		VALUES ($1, $2, $3, $4, $5)`,
		saleID, it.ProductID, it.Quantity, it.PriceAtSaleCents, it.SubtotalCents)
	return err
}

func (r *SaleRepo) DecrementStock(ctx context.Context, tx pgx.Tx, productID, quantity int64) error {
	// CHECK (stock >= 0) in the database is the backstop if this ever gets past the service check.
	_, err := tx.Exec(ctx, `
		UPDATE products SET stock = stock - $2, updated_at = now()
		WHERE id = $1`, productID, quantity)
	return err
}

func (r *SaleRepo) InsertMovement(ctx context.Context, tx pgx.Tx, productID, quantity int64, reason string, userID int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO stock_movements (product_id, type, quantity, reason, created_by)
		VALUES ($1, 'out', $2, $3, $4)`,
		productID, quantity, reason, userID)
	return err
}

func (r *SaleRepo) UpdateTotal(ctx context.Context, tx pgx.Tx, saleID, totalCents int64) error {
	_, err := tx.Exec(ctx, `
		UPDATE sales SET total_cents = $2, updated_at = now()
		WHERE id = $1`, saleID, totalCents)
	return err
}