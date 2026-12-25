package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/ZamiFaiz24/pos-backend-go/internal/apperror"
	"github.com/ZamiFaiz24/pos-backend-go/internal/auth"
	"github.com/ZamiFaiz24/pos-backend-go/internal/handler"
	"github.com/ZamiFaiz24/pos-backend-go/internal/repository"
)

// Auth reads "Authorization: Bearer {id}|{plain}" and stores the identity in the context.
func Auth(tokens *repository.TokenRepo) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")

			id, plain, ok := auth.ParseToken(raw)
			if !ok {
				handler.RespondError(w, apperror.ErrUnauthenticated)
				return
			}

			user, err := tokens.FindUser(r.Context(), id, auth.HashToken(plain))
			if errors.Is(err, apperror.ErrNotFound) {
				handler.RespondError(w, apperror.ErrUnauthenticated)
				return
			}
			if err != nil {
				handler.RespondError(w, err)
				return
			}

			ctx := auth.WithIdentity(r.Context(), auth.Identity{User: user, TokenID: id})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Admin must run after Auth. It rejects authenticated users who are not admins.
func Admin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := auth.FromContext(r.Context())
		if !ok {
			handler.RespondError(w, apperror.ErrUnauthenticated)
			return
		}
		if id.User.Role != "admin" {
			handler.RespondError(w, apperror.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}