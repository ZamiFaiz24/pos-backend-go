package dto

import "time"

type CategoryRequest struct {
	Name string `json:"name" validate:"required,max=255"`
}

type CategoryResponse struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}