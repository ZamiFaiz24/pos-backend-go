package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/ZamiFaiz24/pos-backend-go/internal/model"
)

type contextKey struct{}

// Identity is the authenticated user and the token that was used.
type Identity struct {
	User    model.User
	TokenID int64
}

func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, contextKey{}, id)
}

func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(contextKey{}).(Identity)
	return id, ok
}

// NewToken returns 64 random hex characters. Only its hash is stored.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// HashToken returns the SHA-256 hex digest, 64 characters, matching CHAR(64).
func HashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// ParseToken splits a client token in the form "{id}|{plain}".
func ParseToken(raw string) (int64, string, bool) {
	idPart, plain, found := strings.Cut(raw, "|")
	if !found || plain == "" {
		return 0, "", false
	}
	id, err := strconv.ParseInt(idPart, 10, 64)
	if err != nil {
		return 0, "", false
	}
	return id, plain, true
}