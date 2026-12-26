# Technical Specification: Mini POS Backend (Go)

**Status:** Draft v0.1
**Reference:** PRD Mini POS Backend (Go), sections 4 (Flows), 5 (Business Rules), and 8 (Technical Decisions)
**API contract source:** Laravel version `laravel-mini-pos-backend-lab`

---

## 1. Stack and Versions

| Need | Choice | Notes |
|---|---|---|
| Language | Go 1.22 or newer | The built-in routing patterns are not used, since the router is `chi` |
| Router | `github.com/go-chi/chi/v5` | Middleware shaped as `func(http.Handler) http.Handler` |
| Database | PostgreSQL 16 | Runs through locally |
| DB driver | `github.com/jackc/pgx/v5` (`pgxpool`) | Plain SQL, no ORM |
| Migrations | `github.com/golang-migrate/migrate/v4` | `.up.sql` and `.down.sql` files |
| Validation | `github.com/go-playground/validator/v10` | `validate` tags on request structs |
| Password hashing | `golang.org/x/crypto/bcrypt` | Equivalent of `Hash::check` in Laravel |
| Token hashing | `crypto/sha256` | The plain token is only sent once, at login |
| Config | Environment variables, read with `os.Getenv` | `.env` file only for development, via `godotenv` |
| Testing | `testing` + `net/http/httptest` | Integration tests use a real PostgreSQL |

---

## 2. Detailed Folder Structure

Each folder has one responsibility. Dependencies point downward: `handler` → `service` → `repository` → `database`. Master data CRUD is the exception: handlers call repositories directly, because there is no business logic in between (see ADR-009). The packages `model`, `apperror`, and `money` may be used by all layers.

```
pos-backend-go/
├── cmd/
│   ├── api/main.go           # wiring: config → db pool → repository → service → handler → router → server
│   └── seed/main.go          # initial data (admin, cashier, categories, suppliers, products)
├── internal/
│   ├── config/config.go      # Config struct + Load() from env
│   ├── database/postgres.go  # NewPool(ctx, dsn) *pgxpool.Pool
│   ├── router/router.go      # New(deps) http.Handler: registers all routes
│   ├── middleware/
│   │   ├── auth.go           # read Bearer token, find user, store in context
│   │   ├── admin.go          # check admin role, reply 403 if not admin
│   │   └── recover.go        # catch panics, reply 500
│   ├── handler/
│   │   ├── auth.go           # POST /api/login, POST /api/logout, GET /api/user
│   │   ├── category.go       # CRUD category (calls repository directly)
│   │   ├── supplier.go       # CRUD supplier (calls repository directly)
│   │   ├── product.go        # CRUD product (calls repository directly)
│   │   ├── sale.go           # POST /api/sales (calls service)
│   │   └── response.go       # writeJSON, writeError, decodeAndValidate
│   ├── service/
│   │   ├── auth_service.go   # login, create token, revoke token
│   │   └── sale_service.go   # CreateSale: transaction, lock, stock, movement
│   ├── repository/
│   │   ├── user_repo.go
│   │   ├── token_repo.go
│   │   ├── category_repo.go
│   │   ├── supplier_repo.go
│   │   ├── product_repo.go   # includes list queries with search, filters, and pagination
│   │   ├── sale_repo.go      # insert sale, sale_item, stock_movement
│   │   └── tx.go             # helper to run a function inside a transaction
│   ├── model/                # domain structs without JSON tags
│   ├── dto/                  # request and response structs, with JSON tags and validation
│   ├── money/money.go        # ParseCents and FormatCents (see ADR-010)
│   └── apperror/errors.go    # sentinel errors (ErrNotFound, ErrConflict, ...) and ValidationError
├── migrations/
│   ├── 000001_create_users.up.sql
│   ├── 000002_create_categories.up.sql
│   ├── 000003_create_suppliers.up.sql
│   ├── 000004_create_products.up.sql
│   ├── 000005_create_sales.up.sql
│   ├── 000006_create_sale_items.up.sql
│   ├── 000007_create_stock_movements.up.sql
│   └── 000008_create_personal_access_tokens.up.sql
├── tests/
│   ├── helpers_test.go       # test DB setup, table reset, seed data
│   ├── product_test.go       # done
│   ├── category_test.go      # pending
│   ├── supplier_test.go      # pending
│   ├── sale_test.go          # pending (G4)
│   └── auth_test.go          # pending (G3)
├── docs/                     # PRD, spec, ADRs
├── .env.example
├── Makefile                  # run, test, migrate-up, migrate-down, seed
├── go.mod
└── README.md
```

### Notes per layer

- **handler**: reads the request, validates it, calls a repository (master data) or a service (login and sales), and writes the response. No SQL and no business rules here.
- **service**: composes business flows that have rules, such as login and sales. Does not receive `*http.Request` and does not return HTTP status codes.
- **repository**: all SQL lives here. Each function receives a `context.Context` and, if needed, a `pgx.Tx`. Database errors are translated into `apperror` values here (see ADR-011).
- **model**: plain structs that match the tables. Used by services and repositories.
- **dto**: the JSON shape the client sees. Kept separate from `model` so that changing the response shape does not change the table.
- **money**: converts between decimal strings and integer cents (see ADR-010). The only place where price conversion happens.
- **apperror**: `ErrNotFound`, `ErrConflict`, `ErrInsufficientStock`, `ErrEmptySale`, `ErrInvalidCredentials`, and `ErrForbidden`, plus `ValidationError` for field-level messages. Mapping to HTTP status happens in `handler/response.go`, so services do not know about HTTP.

---

## 3. Configuration

| Variable | Example | Required | Notes |
|---|---|---|---|
| `APP_ENV` | `local` | Yes | `local` or `production` |
| `APP_PORT` | `8080` | No | Default `8080` |
| `DATABASE_URL` | `postgres://pos:pos@localhost:5432/pos?sslmode=disable` | Yes | DSN for pgxpool |
| `TEST_DATABASE_URL` | `postgres://pos:pos@localhost:5432/pos_test?sslmode=disable` | Only for tests | Separate database so development data is not wiped |

Rule: all values are read in `config.Load()`. If a required variable is empty, the application stops at startup with a clear error message.

---

## 4. Database Schema

This schema follows the Laravel migrations, with some adjustments agreed in the PRD and the decisions section. The differences are noted in section 4.2.

### 4.1 DDL

Each table has its own migration file, numbered in dependency order. Foreign keys can only reference tables that already exist, so `products` comes before `sale_items`, and `sales` comes before `sale_items`.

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

-- 000006_create_sale_items.up.sql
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

-- 000007_create_stock_movements.up.sql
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

-- 000008_create_personal_access_tokens.up.sql
CREATE TABLE personal_access_tokens (
    id           BIGSERIAL PRIMARY KEY,
    user_id      BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         VARCHAR(255) NOT NULL,
    token_hash   CHAR(64)     NOT NULL UNIQUE,
    last_used_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now()
);
```

### 4.2 Differences from the Laravel Version

| Aspect | Laravel | Go | Reason |
|---|---|---|---|
| Price | `decimal(10,2)` | `BIGINT` in cents (`price_cents`) | Go has no built-in decimal type. Integers avoid floating-point rounding issues |
| Stock | `unsignedInteger` | `INTEGER CHECK (stock >= 0)` | An explicit constraint that works in PostgreSQL, as noted in the README |
| Sale total | `total_amount` decimal | `total_cents` BIGINT | Consistent with prices |
| Enum | `enum` or string | `VARCHAR` + `CHECK` | Easier to change and more portable |
| Timestamp | `timestamp` | `TIMESTAMPTZ` | Times are stored in UTC |

### 4.3 Indexes

Each index is created in the same migration as its table. The list below matches the migration files exactly:

- `000004_create_products`: `idx_products_name`, `idx_products_category_id`, `idx_products_supplier_id`
- `000005_create_sales`: `idx_sales_user_id`, `idx_sales_created_at`
- `000006_create_sale_items`: `idx_sale_items_sale_id`, `idx_sale_items_product_id`
- `000007_create_stock_movements`: `idx_stock_movements_product_id`
- `000008_create_personal_access_tokens`: `idx_personal_access_tokens_user_id`

PostgreSQL does not create indexes automatically for foreign key columns, so each one listed above is created explicitly. Other indexes will be added only if a query turns out to be slow.

---

## 5. API Contract

All routes use the prefix `/api`, the same as Laravel. Requests and responses use JSON.

### 5.1 General Conventions

- Required header for protected endpoints: `Authorization: Bearer {token}`
- Success response: `{"message": "...", "data": {...}}`
- List response: `{"data": [...], "meta": {"current_page", "per_page", "total", "last_page"}}`
- Error response: `{"message": "..."}`. Validation errors also include `"errors": {"field": ["message"]}`
- Prices are sent as decimal strings, for example `"12.50"`. This is an approved decision, see ADR-007

### 5.2 Endpoint List

| Method | Path | Access | Success status | Notes |
|---|---|---|---|---|
| POST | `/api/login` | Public | 200 | Returns a token |
| POST | `/api/logout` | Logged in | 200 | Deletes the token in use |
| GET | `/api/user` | Logged in | 200 | Data of the logged-in user |
| GET | `/api/categories` | Public | 200 | With pagination |
| GET | `/api/categories/{id}` | Public | 200 | |
| POST | `/api/categories` | Admin | 201 | |
| PUT | `/api/categories/{id}` | Admin | 200 | |
| DELETE | `/api/categories/{id}` | Admin | 200 | Rejected if products still use it |
| GET | `/api/suppliers` | Public | 200 | With pagination |
| GET | `/api/suppliers/{id}` | Public | 200 | |
| POST | `/api/suppliers` | Admin | 201 | |
| PUT | `/api/suppliers/{id}` | Admin | 200 | |
| DELETE | `/api/suppliers/{id}` | Admin | 200 | Related products have their link removed |
| GET | `/api/products` | Public | 200 | Search, filters, pagination |
| GET | `/api/products/{id}` | Public | 200 | |
| POST | `/api/products` | Admin | 201 | |
| PUT | `/api/products/{id}` | Admin | 200 | The `stock` field is not accepted |
| DELETE | `/api/products/{id}` | Admin | 200 | Rejected if the product has been sold |
| POST | `/api/sales` | Logged in | 201 | Sales transaction |

### 5.3 Main Request and Response Details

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

Note: the returned token is the plain value. The database only stores the SHA-256 hash of that token.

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

Validation rules:
- `category_id`: required, must exist in `categories`
- `supplier_id`: optional, if provided it must exist in `suppliers`
- `sku`: required, maximum 255 characters, unique
- `name`: required, maximum 255 characters
- `price`: required, non-negative decimal, maximum 99999999.99
- `stock`: required, non-negative integer

Response 201: `{"message": "Product created successfully.", "data": {...}}`

**PUT /api/products/{id}**

Same request as POST, but `stock` is not accepted. If `stock` is sent, the server ignores that field and does not return an error, the same as the Laravel version, which removes the field from the request. This is consistent with BR-10 in the PRD.

**GET /api/products**

Query parameters: `search` (searches `name` and `sku`), `category_id`, `supplier_id`, `page`, and `per_page` (default 10, maximum 100).

Example item in the response:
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

Validation rules:
- `items`: required, at least one element
- `items[].product_id`: required, integer, must exist, must not be duplicated within one transaction
- `items[].quantity`: required, integer, minimum 1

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

Response 422 if stock is insufficient: `{"message": "Insufficient stock for product: Kopi Susu 200ml."}`

### 5.4 Mapping Errors to HTTP Status

| Sentinel error | HTTP status | Example message |
|---|---|---|
| Request validation failed | 422 | General message and `errors` per field |
| `ErrInvalidCredentials` | 401 | Invalid email or password. |
| Token missing or invalid | 401 | Unauthenticated. |
| `ErrForbidden` (not an admin) | 403 | Only administrators can perform this action. |
| `ErrNotFound` | 404 | Resource not found. |
| `ErrEmptySale` | 422 | Sale must contain at least one item. |
| `InsufficientStockError` (struct, see ADR-012) | 422 | Insufficient stock for product: {name}. |
| `ErrEmptySale` | 422 | Sale must contain at least one item. |
| Foreign key violation (product already sold, category still in use) | 409 | Resource is still in use. |
| Unexpected error | 500 | Internal server error. (details are only logged) |
| Unique violation on sku | 422 | The sku has already been taken. |
| Unique violation on contact_info | 422 | The contact info has already been taken. |
| Foreign key violation on category_id or supplier_id | 422 | The selected category_id is invalid. |

Messages stay in English, the same as the Laravel version, which makes comparison easier.

---

## 6. Technical Flow for Sales

This is the implementation of the flow in PRD section 4.3. All steps run inside one transaction, managed by `repository.WithTx`.

1. `handler/sale.go` decodes the JSON, validates it, and calls `service.CreateSale(ctx, userID, lines)`.
2. `service.CreateSale` rejects an empty list with `ErrEmptySale`, and rejects duplicate `product_id` values with a `ValidationError` on `items`.
3. The service copies the lines and sorts them by `product_id` in ascending order.
4. Inside the transaction, the service first inserts the `sales` row, then for each line in sorted order:
   - Locks the product with `SELECT ... FOR UPDATE`. If the product does not exist, returns a `ValidationError` on `product_id`.
   - If `stock < quantity`, returns `InsufficientStockError` with the product name.
   - Inserts `sale_items` with `price_at_sale_cents` copied from the locked product (price snapshot, BR-05).
   - Decrements `products.stock`.
   - Inserts `stock_movements` with `type = 'out'` and `reason = 'Sale #{id}'`.
5. Updates `sales.total_cents` with the sum of all subtotals, then commits.
6. If any step returns an error, the transaction rolls back and nothing is saved.

**Why sorted locks.** Two sales that touch the same products always acquire row locks in the same order, so neither can hold a lock the other is waiting for. Without sorting, two sales with lines `[1, 2]` and `[2, 1]` could deadlock.

**Database backstop.** `CHECK (stock >= 0)` on `products` stays in place. If a bug in the service ever passed the stock check, PostgreSQL would still reject the update, and the transaction would roll back.

---

## 7. Test Strategy

| Layer | Test type | Example |
|---|---|---|
| Service | Unit test with a real repository | Calculate subtotal, validate empty items |
| Repository | Integration test with a test PostgreSQL | Product search and filter queries |
| Handler and router | Integration test with `httptest` | Wrong login returns 401 |
| Full transaction | Integration | Full rollback when one item has insufficient stock |
| Concurrency | Integration with goroutines | 20 parallel requests for a product with stock 10, final stock is not negative |

### Current Status

Integration tests cover all master data endpoints and authentication:

- `tests/helpers_test.go`: database reset, seed data, and login helpers
- `tests/auth_test.go`: login, logout, token requirement, and role checks
- `tests/category_test.go`: CRUD and in-use deletion
- `tests/supplier_test.go`: CRUD, unique contact validation, and `SET NULL` on delete
- `tests/product_test.go`: CRUD, search, pagination, and the stock rule

Sales tests are pending and will be added in G4.

Every test that touches the database resets its tables at the start (`TRUNCATE ... RESTART IDENTITY CASCADE`) and uses a `TEST_DATABASE_URL` separate from the development database.

Planned command: `make test` runs `go test ./... -count=1`.

---

## 8. Approved Technical Decisions

The following four decisions were approved. The reasons are in ADR-007.

1. **Price as a decimal string in the API, integer cents in the database.** The alternative was sending integer cents to the API as well. The chosen approach keeps the API contract similar to the Laravel version.
2. **Pagination uses a simplified `data` and `meta` shape**, not Laravel's default format with `links`.
3. **Validation errors use `errors` per field**, as in Laravel.
4. **Foreign key violations return `409`**, so clients can tell them apart from validation errors.

---

## 9. Outside This Document

- Detailed implementation of each function (sample code) will be written during coding, not in the specification.
- ADRs for each decision in section 8 have been written (see `adr.md`).