package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ZamiFaiz24/pos-backend-go/internal/apperror"
	"github.com/ZamiFaiz24/pos-backend-go/internal/model"
)

type ProductFilter struct {
	Search     string
	CategoryID *int64
	SupplierID *int64
	Page       int
	PerPage    int
}

type ProductInput struct {
	CategoryID int64
	SupplierID *int64
	SKU        string
	Name       string
	PriceCents int64
	Stock      int64 // used only on create
}

type ProductRepo struct {
	pool *pgxpool.Pool
}

func NewProductRepo(pool *pgxpool.Pool) *ProductRepo {
	return &ProductRepo{pool: pool}
}

// productSelect joins category and supplier so the handler gets names in one query.
// LEFT JOIN on suppliers because supplier_id can be NULL.
const productSelect = `
	SELECT p.id, p.category_id, c.name, p.supplier_id, s.name,
	       p.sku, p.name, p.price_cents, p.stock, p.created_at, p.updated_at
	FROM products p
	JOIN categories c ON c.id = p.category_id
	LEFT JOIN suppliers s ON s.id = p.supplier_id`

// scanner is satisfied by both pgx.Row and pgx.Rows.
type scanner interface {
	Scan(dest ...any) error
}

func scanProduct(s scanner) (model.Product, error) {
	var p model.Product
	err := s.Scan(
		&p.ID, &p.CategoryID, &p.CategoryName, &p.SupplierID, &p.SupplierName,
		&p.SKU, &p.Name, &p.PriceCents, &p.Stock, &p.CreatedAt, &p.UpdatedAt,
	)
	return p, err
}

func (r *ProductRepo) List(ctx context.Context, f ProductFilter) ([]model.Product, int64, error) {
	var where []string
	var args []any

	// Each filter adds one placeholder. Values always go through args, never into the SQL string.
	if f.Search != "" {
		args = append(args, "%"+f.Search+"%")
		where = append(where, fmt.Sprintf("(p.name ILIKE $%d OR p.sku ILIKE $%d)", len(args), len(args)))
	}
	if f.CategoryID != nil {
		args = append(args, *f.CategoryID)
		where = append(where, fmt.Sprintf("p.category_id = $%d", len(args)))
	}
	if f.SupplierID != nil {
		args = append(args, *f.SupplierID)
		where = append(where, fmt.Sprintf("p.supplier_id = $%d", len(args)))
	}

	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	// Total is counted with the same filters, so pagination meta matches the results.
	var total int64
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM products p"+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, f.PerPage, (f.Page-1)*f.PerPage)
	query := fmt.Sprintf("%s%s ORDER BY p.id LIMIT $%d OFFSET $%d",
		productSelect, clause, len(args)-1, len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []model.Product
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

func (r *ProductRepo) Get(ctx context.Context, id int64) (model.Product, error) {
	p, err := scanProduct(r.pool.QueryRow(ctx, productSelect+" WHERE p.id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return p, apperror.ErrNotFound
	}
	return p, err
}

func (r *ProductRepo) Create(ctx context.Context, in ProductInput) (model.Product, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		INSERT INTO products (category_id, supplier_id, sku, name, price_cents, stock)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		in.CategoryID, in.SupplierID, in.SKU, in.Name, in.PriceCents, in.Stock,
	).Scan(&id)
	if err != nil {
		return model.Product{}, productWriteError(err)
	}
	return r.Get(ctx, id)
}

// Update never touches stock. Stock only changes through sales and the seeder (BR-10).
func (r *ProductRepo) Update(ctx context.Context, id int64, in ProductInput) (model.Product, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE products
		SET category_id = $2, supplier_id = $3, sku = $4, name = $5,
		    price_cents = $6, updated_at = now()
		WHERE id = $1`,
		id, in.CategoryID, in.SupplierID, in.SKU, in.Name, in.PriceCents,
	)
	if err != nil {
		return model.Product{}, productWriteError(err)
	}
	if tag.RowsAffected() == 0 {
		return model.Product{}, apperror.ErrNotFound
	}
	return r.Get(ctx, id)
}

func (r *ProductRepo) Delete(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, id)
	if err != nil {
		// 23503: sale_items still reference this product (ON DELETE RESTRICT, BR-07).
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return apperror.ErrConflict
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperror.ErrNotFound
	}
	return nil
}

// productWriteError translates database errors on insert and update into field errors.
// Constraint names follow PostgreSQL defaults: <table>_<column>_fkey and <table>_<column>_key.
func productWriteError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}

	switch pgErr.Code {
	case "23505": // unique_violation: only sku is unique
		return &apperror.ValidationError{
			Message: "The given data was invalid.",
			Errors: map[string][]string{
				"sku": {"The sku has already been taken."},
			},
		}
	case "23503": // foreign_key_violation: category or supplier does not exist
		field := "category_id"
		if pgErr.ConstraintName == "products_supplier_id_fkey" {
			field = "supplier_id"
		}
		return &apperror.ValidationError{
			Message: "The given data was invalid.",
			Errors: map[string][]string{
				field: {fmt.Sprintf("The selected %s is invalid.", field)},
			},
		}
	}
	return err
}