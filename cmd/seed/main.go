package main

import (
	"context"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"

	"github.com/ZamiFaiz24/pos-backend-go/internal/config"
	"github.com/ZamiFaiz24/pos-backend-go/internal/database"
)

func main() {
	// Load .env for local development, same as cmd/api.
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	steps := []struct {
		name string
		fn   func(context.Context, *pgxpool.Pool) error
	}{
		{"users", seedUsers},
		{"categories", seedCategories},
		{"suppliers", seedSuppliers},
		{"products", seedProducts},
	}

	for _, s := range steps {
		if err := s.fn(ctx, pool); err != nil {
			log.Fatalf("seed %s: %v", s.name, err)
		}
		log.Printf("seeded %s", s.name)
	}
}

// seedUsers creates one admin and one cashier.
// Password is "password" for local development only.
func seedUsers(ctx context.Context, pool *pgxpool.Pool) error {
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	users := []struct {
		name, email, role string
	}{
		{"Admin", "admin@example.com", "admin"},
		{"Cashier", "cashier@example.com", "cashier"},
	}

	for _, u := range users {
		_, err := pool.Exec(ctx, `
			INSERT INTO users (name, email, password_hash, role)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (email) DO NOTHING`,
			u.name, u.email, string(hash), u.role)
		if err != nil {
			return err
		}
	}
	return nil
}

// seedCategories uses WHERE NOT EXISTS because categories.name has no UNIQUE constraint.
func seedCategories(ctx context.Context, pool *pgxpool.Pool) error {
	for _, name := range []string{"Minuman", "Makanan"} {
		_, err := pool.Exec(ctx, `
			INSERT INTO categories (name)
			SELECT $1::varchar
			WHERE NOT EXISTS (SELECT 1 FROM categories WHERE name = $1)`,
			name)
		if err != nil {
			return err
		}
	}
	return nil
}

func seedSuppliers(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO suppliers (name, contact_info)
		VALUES ($1, $2)
		ON CONFLICT (contact_info) DO NOTHING`,
		"PT Sumber Makmur", "021-555-0101")
	return err
}

// Prices are stored in cents: 18000.00 rupiah = 1800000.
func seedProducts(ctx context.Context, pool *pgxpool.Pool) error {
	products := []struct {
		category, supplier, sku, name string
		priceCents, stock             int64
	}{
		{"Minuman", "PT Sumber Makmur", "SKU-001", "Kopi Susu 200ml", 1800000, 50},
		{"Makanan", "PT Sumber Makmur", "SKU-002", "Roti Coklat", 1200000, 30},
		{"Minuman", "PT Sumber Makmur", "SKU-003", "Teh Botol 350ml", 500000, 100},
	}

	for _, p := range products {
		_, err := pool.Exec(ctx, `
			INSERT INTO products (category_id, supplier_id, sku, name, price_cents, stock)
			VALUES (
				(SELECT id FROM categories WHERE name = $1),
				(SELECT id FROM suppliers WHERE name = $2),
				$3, $4, $5, $6
			)
			ON CONFLICT (sku) DO NOTHING`,
			p.category, p.supplier, p.sku, p.name, p.priceCents, p.stock)
		if err != nil {
			return err
		}
	}
	return nil
}
