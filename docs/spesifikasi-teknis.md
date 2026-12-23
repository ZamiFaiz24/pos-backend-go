# Spesifikasi Teknis: Mini POS Backend (Go)

**Status:** Draft v0.1\
**Referensi:** PRD Mini POS Backend (Go), bagian 4 (Alur), 5 (Aturan Bisnis), dan 8 (Keputusan Teknis)\
**Sumber kontrak API:** Versi Laravel `laravel-mini-pos-backend-lab`

---

## 1. Stack dan Versi

| Kebutuhan | Pilihan | Catatan |
| --- | --- | --- |
| Bahasa | Go 1.22 atau lebih baru | Routing pattern bawaan tidak dipakai karena router sudah dipilih `chi` |
| Router | `github.com/go-chi/chi/v5` | Middleware berbentuk `func(http.Handler) http.Handler` |
| Database | PostgreSQL 16 | Dijalankan lewat `docker compose` |
| Driver DB | `github.com/jackc/pgx/v5` (`pgxpool`) | SQL langsung, tanpa ORM |
| Migrasi | `github.com/golang-migrate/migrate/v4` | File `.up.sql` dan `.down.sql` |
| Validasi | `github.com/go-playground/validator/v10` | Tag `validate` pada struct request |
| Hash password | `golang.org/x/crypto/bcrypt` | Padanan `Hash::check` di Laravel |
| Hash token | `crypto/sha256` | Token asli hanya dikirim sekali saat login |
| Config | Environment variable, dibaca dengan `os.Getenv` | File `.env` hanya untuk development lewat `godotenv` |
| Test | `testing` + `net/http/httptest` | Test integrasi memakai PostgreSQL asli |

---

## 2. Struktur Folder Detail

Setiap folder punya satu tanggung jawab. Dependensi hanya mengarah ke bawah: `handler` → `service` → `repository` → `database`. Package `model` dan `apperror` boleh dipakai oleh semua lapisan.

```
pos-backend-go/
├── cmd/
│   ├── api/main.go               # wiring: config → db pool → repository → service → handler → router → server
│   └── seed/main.go              # isi data awal (admin, cashier, kategori, supplier, produk)
├── internal/
│   ├── config/config.go          # struct Config + Load() dari env
│   ├── database/postgres.go      # NewPool(ctx, dsn) *pgxpool.Pool
│   ├── router/router.go          # New(deps) http.Handler: daftar semua route
│   ├── middleware/
│   │   ├── auth.go               # ambil Bearer token, cari user, simpan di context
│   │   ├── admin.go              # cek role admin, balas 403 jika bukan
│   │   └── recover.go            # tangkap panic, balas 500
│   ├── handler/
│   │   ├── auth.go               # POST /api/login, POST /api/logout, GET /api/user
│   │   ├── category.go           # CRUD category
│   │   ├── supplier.go           # CRUD supplier
│   │   ├── product.go            # CRUD product
│   │   ├── sale.go               # POST /api/sales
│   │   ├── response.go           # helper writeJSON, writeError
│   │   └── decode.go             # helper decode JSON + validasi
│   ├── service/
│   │   ├── auth_service.go       # login, buat token, cabut token
│   │   └── sale_service.go       # CreateSale: transaksi, lock, stok, movement
│   ├── repository/
│   │   ├── user_repo.go
│   │   ├── token_repo.go
│   │   ├── category_repo.go
│   │   ├── supplier_repo.go
│   │   ├── product_repo.go       # termasuk query list dengan search dan filter
│   │   ├── sale_repo.go          # insert sale, sale_item, stock_movement
│   │   └── tx.go                 # helper untuk menjalankan fungsi di dalam transaksi
│   ├── model/                    # struct domain tanpa tag JSON
│   ├── dto/                      # struct request dan response, dengan tag JSON dan validasi
│   └── apperror/errors.go        # sentinel error dan tipe ValidationError
├── migrations/
│   ├── 000001_create_users.up.sql
│   ├── 000002_create_categories.up.sql
│   ├── 000003_create_suppliers.up.sql
│   ├── 000004_create_products.up.sql
│   ├── 000005_create_sales.up.sql
│   ├── 000006_create_stock_movements.up.sql
│   └── 000007_create_personal_access_tokens.up.sql
├── tests/
│   ├── helpers_test.go           # setup DB test, reset tabel, buat user dan token
│   ├── sale_test.go
│   ├── product_test.go
│   └── auth_test.go
├── docs/                         # PRD, spesifikasi, ADR
├── docker-compose.yml            # service postgres
├── .env.example
├── Makefile                      # run, test, migrate-up, migrate-down, seed
├── go.mod
└── README.md
```

### Catatan per lapisan

- **handler**: membaca request, memanggil service, dan menulis response. Tidak ada SQL dan tidak ada aturan bisnis di sini.
- **service**: menyusun alur bisnis. Tidak menerima `*http.Request` dan tidak mengembalikan status HTTP.
- **repository**: semua SQL ada di sini. Setiap fungsi menerima `context.Context` dan, jika perlu, `pgx.Tx`.
- **model**: struct murni sesuai tabel. Dipakai service dan repository.
- **dto**: bentuk JSON yang dilihat client. Dipisah dari `model` supaya perubahan bentuk response tidak mengubah tabel.
- **apperror**: `ErrNotFound`, `ErrInsufficientStock`, `ErrEmptySale`, `ErrInvalidCredentials`, dan `ErrForbidden`. Pemetaan ke HTTP status dilakukan di `handler/response.go`, sehingga service tidak tahu soal HTTP.

---

## 3. Konfigurasi

| Variabel | Contoh | Wajib | Keterangan |
| --- | --- | --- | --- |
| `APP_ENV` | `local` | Ya | `local` atau `production` |
| `APP_PORT` | `8080` | Tidak | Default `8080` |
| `DATABASE_URL` | `postgres://pos:pos@localhost:5432/pos?sslmode=disable` | Ya | DSN untuk pgxpool |
| `TEST_DATABASE_URL` | `postgres://pos:pos@localhost:5432/pos_test?sslmode=disable` | Hanya saat test | Database terpisah supaya data development tidak terhapus |

Aturan: semua nilai dibaca di `config.Load()`. Jika variabel wajib kosong, aplikasi berhenti saat start dengan pesan error yang jelas.

---

## 4. Skema Database

Skema ini mengikuti migrasi Laravel, dengan beberapa penyesuaian yang sudah disepakati di PRD dan bagian keputusan. Perbedaannya dicatat di kolom terakhir tabel.

### 4.1 DDL

```sql
-- 000001_create_users.up.sql
CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    name          VARCHAR(255) NOT NULL,
    email         VARCHAR(255) NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    role          VARCHAR(20)  NOT NULL DEFAULT 'cashier'
                  CHECK (role IN ('admin', 'cashier')),
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- 000002_create_categories.up.sql
CREATE TABLE categories (
    id         BIGSERIAL PRIMARY KEY,
    name       VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- 000003_create_suppliers.up.sql
CREATE TABLE suppliers (
    id           BIGSERIAL PRIMARY KEY,
    name         VARCHAR(255) NOT NULL,
    contact_info VARCHAR(255) NOT NULL UNIQUE,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- 000004_create_products.up.sql
CREATE TABLE products (
    id          BIGSERIAL PRIMARY KEY,
    category_id BIGINT       NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
    supplier_id BIGINT                REFERENCES suppliers(id)  ON DELETE SET NULL,
    sku         VARCHAR(255) NOT NULL UNIQUE,
    name        VARCHAR(255) NOT NULL,
    price_cents BIGINT       NOT NULL CHECK (price_cents >= 0),
    stock       INTEGER      NOT NULL DEFAULT 0 CHECK (stock >= 0),
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- 000005_create_sales.up.sql
CREATE TABLE sales (
    id           BIGSERIAL PRIMARY KEY,
    user_id      BIGINT      NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    total_cents  BIGINT      NOT NULL DEFAULT 0 CHECK (total_cents >= 0),
    status       VARCHAR(20) NOT NULL DEFAULT 'completed',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sale_items (
    id                  BIGSERIAL PRIMARY KEY,
    sale_id             BIGINT  NOT NULL REFERENCES sales(id) ON DELETE CASCADE,
    product_id          BIGINT  NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    quantity            INTEGER NOT NULL CHECK (quantity > 0),
    price_at_sale_cents BIGINT  NOT NULL CHECK (price_at_sale_cents >= 0),
    subtotal_cents      BIGINT  NOT NULL CHECK (subtotal_cents >= 0),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 000006_create_stock_movements.up.sql
CREATE TABLE stock_movements (
    id          BIGSERIAL PRIMARY KEY,
    product_id  BIGINT      NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    type        VARCHAR(10) NOT NULL CHECK (type IN ('in', 'out')),
    quantity    INTEGER     NOT NULL CHECK (quantity > 0),
    reason      VARCHAR(255),
    created_by  BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 000007_create_personal_access_tokens.up.sql
CREATE TABLE personal_access_tokens (
    id           BIGSERIAL PRIMARY KEY,
    user_id      BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         VARCHAR(255) NOT NULL,
    token_hash   CHAR(64)     NOT NULL UNIQUE,
    last_used_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now()
);
```

### 4.2 Perbedaan dengan versi Laravel

| Aspek | Laravel | Go | Alasan |
| --- | --- | --- | --- |
| Harga | `decimal(10,2)` | `BIGINT` dalam sen (`price_cents`) | Tidak ada tipe decimal bawaan di Go. Integer menghindari masalah pembulatan float |
| Stok | `unsignedInteger` | `INTEGER CHECK (stock >= 0)` | Constraint eksplisit berlaku di PostgreSQL, sesuai temuan di README |
| Total penjualan | `total_amount` decimal | `total_cents` BIGINT | Konsisten dengan harga |
| Enum | `enum` atau string | `VARCHAR` + `CHECK` | Lebih mudah diubah dan portabel |
| Timestamp | `timestamp` | `TIMESTAMPTZ` | Waktu tersimpan dalam UTC |

### 4.3 Indeks

Tabel dengan pencarian sering: `products(name)`, `products(category_id)`, `products(supplier_id)`, `sales(user_id)`, `sales(created_at)`, `sale_items(sale_id)`, `sale_items(product_id)`, dan `stock_movements(product_id)`. Indeks lain ditambahkan kalau ada query yang lambat. Foreign key di PostgreSQL tidak otomatis membuat indeks, jadi bagian ini perlu ditulis eksplisit.

---

## 5. Kontrak API

Semua route diberi prefix `/api`, sama seperti Laravel. Format request dan response memakai JSON.

### 5.1 Konvensi umum

- Header wajib untuk endpoint terproteksi: `Authorization: Bearer {token}`
- Response sukses: `{"message": "...", "data": {...}}`
- Response daftar: `{"data": [...], "meta": {"current_page", "per_page", "total", "last_page"}}`
- Response error: `{"message": "..."}`. Untuk error validasi juga ada `"errors": {"field": ["pesan"]}`
- Harga dikirim sebagai string desimal, misalnya `"12.50"`. Ini keputusan baru, lihat bagian 8

### 5.2 Daftar endpoint

| Method | Path | Akses | Status sukses | Keterangan |
| --- | --- | --- | --- | --- |
| POST | `/api/login` | Publik | 200 | Mengembalikan token |
| POST | `/api/logout` | Login | 200 | Menghapus token yang dipakai |
| GET | `/api/user` | Login | 200 | Data user yang sedang login |
| GET | `/api/categories` | Publik | 200 | Dengan pagination |
| GET | `/api/categories/{id}` | Publik | 200 |  |
| POST | `/api/categories` | Admin | 201 |  |
| PUT | `/api/categories/{id}` | Admin | 200 |  |
| DELETE | `/api/categories/{id}` | Admin | 200 | Ditolak jika masih dipakai produk |
| GET | `/api/suppliers` | Publik | 200 | Dengan pagination |
| GET | `/api/suppliers/{id}` | Publik | 200 |  |
| POST | `/api/suppliers` | Admin | 201 |  |
| PUT | `/api/suppliers/{id}` | Admin | 200 |  |
| DELETE | `/api/suppliers/{id}` | Admin | 200 | Produk terkait dilepas relasinya |
| GET | `/api/products` | Publik | 200 | Search, filter, pagination |
| GET | `/api/products/{id}` | Publik | 200 |  |
| POST | `/api/products` | Admin | 201 |  |
| PUT | `/api/products/{id}` | Admin | 200 | Field `stock` tidak diterima |
| DELETE | `/api/products/{id}` | Admin | 200 | Ditolak jika pernah terjual |
| POST | `/api/sales` | Login | 201 | Transaksi penjualan |

### 5.3 Detail request dan response utama

**POST /api/login**

Request:

```json
{"email": "admin@example.com", "password": "password"}
```

Response 200:

```json
{
  "message": "Login successful.",
  "user": {"id": 1, "name": "Admin", "email": "admin@example.com", "role": "admin"},
  "token": "4|kX9..."
}
```

Response 401: `{"message": "Invalid email or password."}`

Catatan: token yang dikembalikan adalah nilai asli. Di database hanya tersimpan SHA-256 dari token tersebut.

**POST /api/products**

Request:

```json
{
  "category_id": 1,
  "supplier_id": 2,
  "sku": "SKU-001",
  "name": "Kopi Susu 200ml",
  "price": "18000.00",
  "stock": 50
}
```

Aturan validasi:

- `category_id`: wajib, harus ada di tabel `categories`
- `supplier_id`: opsional, jika diisi harus ada di tabel `suppliers`
- `sku`: wajib, maksimal 255 karakter, unik
- `name`: wajib, maksimal 255 karakter
- `price`: wajib, angka desimal non-negatif, maksimal 99999999.99
- `stock`: wajib, bilangan bulat non-negatif

Response 201: `{"message": "Product created successfully.", "data": {...}}`

**PUT /api/products/{id}**

Request yang sama dengan POST, tetapi `stock` tidak diterima. Jika `stock` dikirim, server mengabaikan field tersebut dan tidak memberi error, sama seperti versi Laravel yang menghapus field dari request. Ini konsisten dengan BR-10 di PRD.

**GET /api/products**

Query parameter: `search` (mencari di `name` dan `sku`), `category_id`, `supplier_id`, `page`, `per_page` (default 10, maksimal 100).

Contoh response item:

```json
{
  "id": 3,
  "sku": "SKU-001",
  "name": "Kopi Susu 200ml",
  "price": "18000.00",
  "stock": 50,
  "category": {"id": 1, "name": "Minuman"},
  "supplier": {"id": 2, "name": "PT Contoh", "contact_info": "021-555"},
  "created_at": "2026-12-23T10:00:00Z",
  "updated_at": "2026-12-23T10:00:00Z"
}
```

**POST /api/sales**

Request:

```json
{
  "items": [
    {"product_id": 3, "quantity": 2},
    {"product_id": 7, "quantity": 1}
  ]
}
```

Aturan validasi:

- `items`: wajib, minimal satu elemen
- `items[].product_id`: wajib, bilangan bulat, harus ada, tidak boleh duplikat dalam satu transaksi
- `items[].quantity`: wajib, bilangan bulat, minimal 1

Response 201:

```json
{
  "message": "Sale created successfully.",
  "data": {
    "id": 15,
    "user_id": 2,
    "total_amount": "36000.00",
    "status": "completed",
    "items": [
      {"product_id": 3, "quantity": 2, "price_at_sale": "18000.00", "subtotal": "36000.00"}
    ],
    "created_at": "2026-12-23T10:05:00Z"
  }
}
```

Response 422 jika stok kurang: `{"message": "Insufficient stock for product: Kopi Susu 200ml."}`

### 5.4 Pemetaan error ke HTTP status

| Sentinel error | HTTP status | Contoh pesan |
| --- | --- | --- |
| Validasi request gagal | 422 | Pesan umum dan `errors` per field |
| `ErrInvalidCredentials` | 401 | Invalid email or password. |
| Token tidak ada atau tidak valid | 401 | Unauthenticated. |
| `ErrForbidden` (bukan admin) | 403 | Only administrators can perform this action. |
| `ErrNotFound` | 404 | Resource not found. |
| `ErrEmptySale` | 422 | Sale must contain at least one item. |
| `ErrInsufficientStock` | 422 | Insufficient stock for product: {nama}. |
| Pelanggaran foreign key (produk masih terjual, kategori masih dipakai) | 409 | Resource is still in use. |
| Error tak terduga | 500 | Internal server error. (detail hanya dicatat di log) |

Pesan dalam bahasa Inggris dipertahankan supaya sama dengan versi Laravel dan memudahkan perbandingan.

---

## 6. Alur Teknis Penjualan

Ini implementasi dari alur di PRD bagian 4.3. Semua langkah di bawah berjalan dalam satu transaksi.

1. `handler/sale.go` mendekode JSON, memvalidasi, lalu memanggil `service.CreateSale(ctx, user, items)`.
2. `service.CreateSale` menolak `items` kosong dengan `ErrEmptySale`.
3. Service membuka transaksi lewat `repository.WithTx(ctx, func(tx pgx.Tx) error { ... })`.
4. Di dalam transaksi, untuk setiap item:
   - Ambil produk dengan `SELECT id, name, price_cents, stock FROM products WHERE id = $1 FOR UPDATE`
   - Jika tidak ditemukan, kembalikan `ErrNotFound`
   - Jika `stock < quantity`, kembalikan `ErrInsufficientStock`
   - Hitung `subtotal_cents = price_cents * quantity`
   - Insert `sale_items` dengan `price_at_sale_cents = price_cents`
   - `UPDATE products SET stock = stock - $1 WHERE id = $2`
   - Insert `stock_movements` dengan `type = 'out'` dan `reason = 'Sale #{id}'`
5. Hitung total dari semua subtotal, lalu `UPDATE sales SET total_cents = $1`.
6. Commit. Jika ada error di langkah mana pun, rollback otomatis.

Urutan pengambilan lock dibuat konsisten, yaitu berdasarkan `product_id` yang sudah diurutkan. Ini mengurangi risiko deadlock jika dua transaksi menyentuh produk yang sama dalam urutan berbeda.

Karena `CHECK (stock >= 0)` ada di database, jika ada bug di service yang lolos dari validasi, PostgreSQL tetap menolak update dan transaksi di-rollback.

---

## 7. Strategi Test

| Lapisan | Jenis test | Contoh |
| --- | --- | --- |
| Service | Unit test dengan repository asli | Hitung subtotal, validasi item kosong |
| Repository | Integrasi dengan PostgreSQL test | Query search dan filter produk |
| Handler dan router | Integrasi dengan `httptest` | Login salah mengembalikan 401 |
| End-to-end transaksi | Integrasi | Rollback penuh saat satu item stoknya kurang |
| Concurrency | Integrasi dengan goroutine | 20 request paralel untuk produk stok 10, hasil akhir stok tidak negatif |

Setiap test yang menyentuh database mereset tabel di awal (`TRUNCATE ... RESTART IDENTITY CASCADE`) dan memakai `TEST_DATABASE_URL` yang terpisah dari database development.

Perintah yang direncanakan: `make test` menjalankan `go test ./... -count=1`.

---

## 8. Keputusan Teknis yang Disetujui

Keempat keputusan berikut sudah disetujui. Alasan lengkapnya ada di ADR-007.

1. Harga dikirim sebagai string desimal di API, dan disimpan sebagai integer sen di database.
2. Format pagination memakai data dan meta yang disederhanakan, tanpa links.
3. Error validasi memakai errors per field, seperti Laravel.
4. Pelanggaran foreign key dibalas 409.

---

## 9. Di Luar Dokumen Ini

- Detail implementasi per fungsi (kode contoh) akan ditulis saat coding, bukan di spesifikasi.
- ADR untuk setiap keputusan di bagian 8 akan dibuat setelah disetujui.
