package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ZamiFaiz24/pos-backend-go/internal/apperror"
	"github.com/ZamiFaiz24/pos-backend-go/internal/model"
)

type TokenRepo struct {
	pool *pgxpool.Pool
}

func NewTokenRepo(pool *pgxpool.Pool) *TokenRepo {
	return &TokenRepo{pool: pool}
}

// Create stores the hash of a new token and returns its id.
func (r *TokenRepo) Create(ctx context.Context, userID int64, name, hash string) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		INSERT INTO personal_access_tokens (user_id, name, token_hash)
		VALUES ($1, $2, $3)
		RETURNING id`, userID, name, hash).Scan(&id)
	return id, err
}

// FindUser looks up the token by id and hash, then returns its owner.
func (r *TokenRepo) FindUser(ctx context.Context, tokenID int64, hash string) (model.User, error) {
	var u model.User
	err := r.pool.QueryRow(ctx, `
		SELECT u.id, u.name, u.email, u.password_hash, u.role
		FROM personal_access_tokens t
		JOIN users u ON u.id = t.user_id
		WHERE t.id = $1 AND t.token_hash = $2`, tokenID, hash).
		Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, apperror.ErrNotFound
	}
	return u, err
}

// Delete revokes a token. Logout uses this.
func (r *TokenRepo) Delete(ctx context.Context, tokenID int64) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM personal_access_tokens WHERE id = $1`, tokenID)
	return err
}