package apperror

import "errors"

var (
	ErrNotFound           = errors.New("resource not found")
	ErrConflict           = errors.New("resource is still in use")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUnauthenticated    = errors.New("unauthenticated")
	ErrForbidden          = errors.New("forbidden")
	ErrEmptySale          = errors.New("sale must contain at least one item")
)

// ValidationError carries per-field messages for a 422 response.
type ValidationError struct {
	Message string
	Errors  map[string][]string
}

func (e *ValidationError) Error() string { return e.Message }

// InsufficientStockError names the product that could not be fulfilled.
type InsufficientStockError struct {
	Product string
}

func (e *InsufficientStockError) Error() string {
	return "insufficient stock for product: " + e.Product
}