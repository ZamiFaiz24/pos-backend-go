package model

import "time"

type SaleItem struct {
	ProductID        int64
	Quantity         int64
	PriceAtSaleCents int64
	SubtotalCents    int64
}

type Sale struct {
	ID         int64
	UserID     int64
	TotalCents int64
	Status     string
	CreatedAt  time.Time
	Items      []SaleItem
}