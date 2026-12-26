package dto

import "time"

type SaleItemRequest struct {
	ProductID int64 `json:"product_id" validate:"required"`
	Quantity  int64 `json:"quantity" validate:"required,min=1"`
}

type SaleRequest struct {
	Items []SaleItemRequest `json:"items" validate:"required,min=1,dive"`
}

type SaleItemResponse struct {
	ProductID   int64  `json:"product_id"`
	Quantity    int64  `json:"quantity"`
	PriceAtSale string `json:"price_at_sale"`
	Subtotal    string `json:"subtotal"`
}

type SaleResponse struct {
	ID          int64              `json:"id"`
	UserID      int64              `json:"user_id"`
	TotalAmount string             `json:"total_amount"`
	Status      string             `json:"status"`
	Items       []SaleItemResponse `json:"items"`
	CreatedAt   time.Time          `json:"created_at"`
}