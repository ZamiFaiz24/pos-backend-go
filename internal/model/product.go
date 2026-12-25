package model

import "time"

type Product struct {
	ID           int64
	CategoryID   int64
	CategoryName string
	SupplierID   *int64
	SupplierName *string
	SKU          string
	Name         string
	PriceCents   int64
	Stock        int64
	CreatedAt    time.Time
	UpdatedAt    time.Time
}