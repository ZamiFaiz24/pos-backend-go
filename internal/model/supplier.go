package model

import "time"

type Supplier struct {
	ID          int64
	Name        string
	ContactInfo string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}