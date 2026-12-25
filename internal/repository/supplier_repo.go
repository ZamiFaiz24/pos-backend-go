package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ZamiFaiz24/pos-backend-go/internal/apperror"
	"github.com/ZamiFaiz24/pos-backend-go/internal/model"
)

type SupplierRepo struct {
	pool *pgxpool.Pool
}

func NewSupplierRepo(pool *pgxpool.Pool) *SupplierRepo {
	return &SupplierRepo{pool: pool}
}

func (r *SupplierRepo) List(ctx context.Context) ([]model.Supplier, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, contact_info, created_at, updated_at
		FROM suppliers
		ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Supplier
	for rows.Next() {
		var s model.Supplier
		if err := rows.Scan(&s.ID, &s.Name, &s.ContactInfo, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *SupplierRepo) Get(ctx context.Context, id int64) (model.Supplier, error) {
	var s model.Supplier
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, contact_info, created_at, updated_at
		FROM suppliers WHERE id = $1`, id).
		Scan(&s.ID, &s.Name, &s.ContactInfo, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, apperror.ErrNotFound
	}
	return s, err
}

func (r *SupplierRepo) Create(ctx context.Context, name, contact string) (model.Supplier, error) {
	var s model.Supplier
	err := r.pool.QueryRow(ctx, `
		INSERT INTO suppliers (name, contact_info) VALUES ($1, $2)
		RETURNING id, name, contact_info, created_at, updated_at`, name, contact).
		Scan(&s.ID, &s.Name, &s.ContactInfo, &s.CreatedAt, &s.UpdatedAt)
	return s, uniqueContactError(err)
}

func (r *SupplierRepo) Update(ctx context.Context, id int64, name, contact string) (model.Supplier, error) {
	var s model.Supplier
	err := r.pool.QueryRow(ctx, `
		UPDATE suppliers SET name = $2, contact_info = $3, updated_at = now()
		WHERE id = $1
		RETURNING id, name, contact_info, created_at, updated_at`, id, name, contact).
		Scan(&s.ID, &s.Name, &s.ContactInfo, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, apperror.ErrNotFound
	}
	return s, uniqueContactError(err)
}

// Deleting a supplier does not fail: products.supplier_id is ON DELETE SET NULL (BR-08).
func (r *SupplierRepo) Delete(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM suppliers WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperror.ErrNotFound
	}
	return nil
}

// uniqueContactError turns a unique violation (23505) into a 422 with a field message.
func uniqueContactError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return &apperror.ValidationError{
			Message: "The given data was invalid.",
			Errors: map[string][]string{
				"contact_info": {"The contact info has already been taken."},
			},
		}
	}
	return err
}