package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"

	"github.com/ZamiFaiz24/pos-backend-go/internal/apperror"
)

var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New()
	// Use JSON tag names in error keys, so "product_id" stays "product_id".
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "" || name == "-" {
			return fld.Name
		}
		return name
	})
	return v
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError maps domain errors to HTTP status codes in one place.
func writeError(w http.ResponseWriter, err error) {
	var ve *apperror.ValidationError
	var ise *apperror.InsufficientStockError
	switch {
	case errors.As(err, &ve):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"message": ve.Message,
			"errors":  ve.Errors,
		})
	case errors.As(err, &ise):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"message": fmt.Sprintf("Insufficient stock for product: %s.", ise.Product),
		})
	case errors.Is(err, apperror.ErrEmptySale):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"message": "Sale must contain at least one item.",
		})
	case errors.Is(err, apperror.ErrInvalidCredentials):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "Invalid email or password."})
	case errors.Is(err, apperror.ErrUnauthenticated):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "Unauthenticated."})
	case errors.Is(err, apperror.ErrForbidden):
		writeJSON(w, http.StatusForbidden, map[string]string{"message": "Only administrators can perform this action."})
	case errors.Is(err, apperror.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"message": "Resource not found."})
	case errors.Is(err, apperror.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"message": "Resource is still in use."})
	default:
		log.Printf("internal error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"message": "Internal server error."})
	}
}

// RespondError lets middleware reply with the same error format as handlers.
func RespondError(w http.ResponseWriter, err error) {
	writeError(w, err)
}

// decodeAndValidate reads the JSON body and validates it against struct tags.
func decodeAndValidate(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return &apperror.ValidationError{Message: "Invalid JSON body."}
	}

	err := validate.Struct(dst)
	if err == nil {
		return nil
	}

	errs := map[string][]string{}
	var ves validator.ValidationErrors
	if errors.As(err, &ves) {
		for _, fe := range ves {
			field := fe.Field()
			errs[field] = append(errs[field], fmt.Sprintf("The %s field is %s.", field, fe.Tag()))
		}
	}
	return &apperror.ValidationError{Message: "The given data was invalid.", Errors: errs}
}