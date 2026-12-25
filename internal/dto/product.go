package dto

import "time"

type ProductRequest struct {
	CategoryID int64  `json:"category_id" validate:"required"`
	SupplierID *int64 `json:"supplier_id"`
	SKU        string `json:"sku" validate:"required,max=255"`
	Name       string `json:"name" validate:"required,max=255"`
	Price      string `json:"price" validate:"required"`
	// Stock is only read on create. Update ignores it (BR-10).
	Stock *int64 `json:"stock"`
}

type CategoryRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type SupplierRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type ProductResponse struct {
	ID        int64        `json:"id"`
	SKU       string       `json:"sku"`
	Name      string       `json:"name"`
	Price     string       `json:"price"`
	Stock     int64        `json:"stock"`
	Category  CategoryRef  `json:"category"`
	Supplier  *SupplierRef `json:"supplier"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}