# PRD: Mini POS + Inventory Backend (Go)

**Status:** Draft v0.1
**Owner:** ZamiFaiz24
**Reference:** Laravel version `laravel-mini-pos-backend-lab`

---

## 1. Background and Goals

This project is a port of the Mini POS + Inventory backend from Laravel to Go. Its main purpose is to **learn Go seriously** using a domain that is already well understood, not to build a production-ready product.

**Learning goals:**
- Understand Go backend patterns: handlers, services, repositories, middleware, and error handling
- Master database transactions and row locking with plain SQL (`pgx`)
- Compare Laravel and Go design decisions consciously, and record them
- Produce a portfolio piece that can be explained in a Junior Backend Developer interview

**Non-goals:**
- Not for production. No cloud deployment in the early phase
- Not a frontend (no UI, Inertia, or Vue from the old version)
- Not aiming for 100% feature parity. Understanding comes first

---

## 2. Users and Roles

| Role | Description | Access |
|---|---|---|
| **Admin** | Manages master data and stock | Read and write master data, can make sales |
| **Cashier** | Point-of-sale operator | Read master data, can make sales, cannot write master data |
| **Guest** | Not logged in | Read `categories`, `products`, `suppliers` |

---

## 3. Feature Scope

### 3.1 Master Data (Category, Supplier, Product)
- CRUD for `categories`, `suppliers`, and `products`
- Listing with pagination, search (name or SKU for products), and filters `category_id` and `supplier_id`
- Input validation at the request level
- Consistent JSON responses
- **Rule:** the `stock` of a product cannot be changed through the update endpoint. Stock only changes through sales (and the seeder)

### 3.2 Authentication and Authorization
- Login with email and password, returns a token
- Token is sent in the header `Authorization: Bearer {token}`
- Logout deletes the token currently in use
- Auth middleware for protected endpoints
- Admin middleware for endpoints that write master data

### 3.3 Sales (Sale)
- A cashier creates a transaction with one or more items
- Each item has a `product_id` and a `quantity`
- The system calculates the price from the product's price at that moment and stores it as a snapshot (`price_at_sale`)
- Stock is reduced, and every reduction is recorded in `stock_movements`
- The transaction is **all-or-nothing**: if one item fails, everything is rolled back

### 3.4 Out of Scope (Early Phase)
- Manual restock or stock correction (same limitation as the Laravel version)
- Refunds or cancelling transactions
- Sales reports (will come in the optional phase)
- Queues, schedulers, and notifications
- Multi-branch

---

## 4. User Flows

### 4.1 Login Flow
1. Client sends `POST /login` with email and password
2. Server validates the input. If invalid, reply `422`
3. Server looks up the user by email, then checks the password hash
4. If it fails, reply `401` with a generic message (do not reveal whether the email exists)
5. If it succeeds, create a new token, store its hash in the database, and reply `200` with the token and user data

### 4.2 Accessing a Protected Endpoint
1. Client sends a request with the header `Authorization: Bearer {token}`
2. The auth middleware looks up the token in the database by its hash
3. If not found, reply `401`
4. If found, store the user in the request context and continue to the handler
5. For admin endpoints, the admin middleware checks the role. If the user is not an admin, reply `403`

### 4.3 Sales Flow (Core of the System)
1. The cashier sends `POST /sales` with a list of items
2. Validate the input: at least one item, `product_id` must exist, `quantity` at least 1, and no duplicate `product_id`
3. Start a database transaction
4. For each item:
   a. Fetch the product with `SELECT ... FOR UPDATE` (lock the row)
   b. Check `stock >= quantity`. If not, roll back the transaction and reply `422` with a clear message
   c. Calculate `subtotal = price * quantity` in cents
   d. Save the `sale_item` with the price snapshot
   e. Reduce the product's stock
   f. Record a `stock_movement` of type `out`
5. Calculate the total, update `sale`, then commit
6. Reply `201` with the full transaction data
7. If an unexpected error occurs, roll back automatically and reply `500`

```
POST /sales
  │
  ├─ validate input ──(fails)──► 422
  │
  BEGIN TX
  │
  ├─ for each item:
  │    ├─ SELECT product FOR UPDATE
  │    ├─ enough stock? ──(no)──► ROLLBACK ──► 422
  │    ├─ insert sale_item (price snapshot)
  │    ├─ decrease stock
  │    └─ insert stock_movement (out)
  │
  ├─ update sale total
  COMMIT ──► 201
```

### 4.4 Admin Managing Products
1. Admin sends `POST /products` with product data
2. Validation: `sku` must be unique, `category_id` must exist, `price` and `stock` must not be negative
3. If valid, save and reply `201`
4. Updating a product (`PUT /products/{id}`) does not accept the `stock` field
5. Deleting a product that has been sold is rejected by the database (foreign key restrict)

---

## 5. Business Rules

| ID | Rule | Enforcement layer |
|---|---|---|
| BR-01 | Stock cannot be negative | Service (primary) + `CHECK (stock >= 0)` in the database |
| BR-02 | Sales transactions must be atomic | Database transaction |
| BR-03 | A sale without items is rejected | Request validation |
| BR-04 | Quantity must be greater than 0 | Request validation and service |
| BR-05 | `price_at_sale` is a snapshot and does not change even if the product price changes | Schema design |
| BR-06 | Every stock reduction is recorded in `stock_movements` | Service, within the same transaction |
| BR-07 | Categories and products that are still in use cannot be deleted | Foreign key restrict |
| BR-08 | Deleting a supplier only removes the link from its products | Foreign key set null |
| BR-09 | Sales history must not be lost when a cashier account is deleted | Foreign key restrict |
| BR-10 | Stock only changes through sales or the seeder | API design (no `stock` field in update) |

---

## 6. Non-Functional Requirements

- **Consistency:** there must be no negative stock even with many parallel requests
- **Security:** passwords are hashed, tokens are stored as hashes, and login error messages do not leak information
- **Readability:** code is split by layer (handler, service, repository) and comments are only added when the reason is not clear from the code
- **Testability:** business logic in the service can be tested without HTTP
- **Configuration:** all configuration comes from environment variables. No credentials are hardcoded

---

## 7. Completion Criteria per Phase

### G0: Foundation
- [✅] The Go project runs with `go run`
- [✅] PostgreSQL runs locally
- [✅] The endpoint `GET /health` returns `200`
- [✅] Configuration is read from environment variables

### G1: Database Schema
- [✅] Migrations for `users`, `categories`, `suppliers`, `products`
- [✅] `CHECK (stock >= 0)` exists on the `products` table
- [✅] Migrations can be applied and rolled back (up and down)
- [✅] Seeder for admin, cashier, and dummy data

### G2: Master Data
- [✅] CRUD for category and supplier works
- [✅] CRUD for product works, and `stock` cannot be changed through update
- [✅] Listing supports pagination, search, and filters
- [✅] Validation rejects invalid input with clear messages
- [✅] Tests for at least one listing endpoint and one write endpoint

### G3: Authentication and Authorization
- [✅] Login returns a token, and a wrong password is rejected with `401`
- [✅] A protected endpoint rejects requests without a token with `401`
- [✅] A cashier gets `403` for master data write endpoints
- [✅] Logout deletes the token

### G4: Sales
- [✅] A sale reduces stock and records `stock_movements`
- [✅] If one item has insufficient stock, the whole transaction is rolled back (no sale, sale_item, or movement is saved)
- [✅] A sale without items or with zero quantity is rejected
- [✅] Concurrency test: parallel requests for a limited-stock product do not make the stock negative
- [✅] The price snapshot stays correct after the product price changes

### G5: Reflection and Comparison (Optional)
- [✅] ADR documents for the main decisions
- [✅] Summary comparing Laravel and Go (amount of code, error clarity, and transaction experience)
- [ ] A README that others can use to run the project

---

## 8. Technical Decisions

The following decisions were agreed for the early phase. The reasons are recorded in the ADRs.

1. **Authentication: opaque token (similar to Sanctum).** A random token is stored as a hash in `personal_access_tokens`. Simpler than JWT.
2. **Router: `chi`.** Its routing and middleware are closest to Laravel's `routes/api.php` and middleware.
3. **Database access: `pgx` with plain SQL.** No ORM. Queries, transactions, and `SELECT ... FOR UPDATE` are written by hand.
4. **Restock: not in this phase.** Same as the Laravel version. Stock only changes through sales and the seeder.
5. **Master data CRUD: handlers call repositories directly.** No service layer for CRUD without business logic (ADR-009).
6. **Prices: integer cents internally, decimal strings in the API.** Conversion is done only in the `money` package (ADR-010).

Database errors are translated into field-level validation messages in the repository (ADR-011).

### 8.1 Folder Structure (Summary)

The structure follows the layer split. Handlers receive requests, services hold business rules, and repositories hold SQL. Dependencies only point inward: handlers call services, services call repositories, and models do not depend on other layers.

```
pos-backend-go/
├── cmd/
│   ├── api/main.go          # entry point: read config, open DB, run server
│   └── seed/main.go         # seeder for admin, cashier, and dummy data
├── internal/
│   ├── config/              # read environment variables
│   ├── database/            # pgxpool connection and transaction helpers
│   ├── router/              # chi setup, route and middleware registration
│   ├── middleware/          # auth (token), admin, recover, logging
│   ├── handler/             # receive requests, call services, write responses
│   ├── service/             # business rules, including the sales logic
│   ├── repository/          # SQL queries per entity
│   ├── model/               # domain structs (Product, Sale, and others)
│   ├── dto/                 # request and response JSON structs
│   └── apperror/            # sentinel errors and mapping to HTTP status
├── migrations/              # *.up.sql and *.down.sql
├── tests/                   # integration tests (httptest + PostgreSQL)
├── docs/                    # PRD, technical spec, ADRs
├── docker-compose.yml
├── .env.example
├── Makefile                 # common commands: run, test, migrate
├── go.mod
└── README.md
```

Mapping to Laravel: `app/Http/Controllers` becomes `internal/handler`, `app/Services` becomes `internal/service`, `app/Models` and `app/Http/Resources` become `internal/model` and `internal/dto`, scattered Eloquent queries become a centralized `internal/repository`, and `database/migrations` becomes `migrations/`.

Rules that are kept: handlers do not write SQL and do not contain business rules. Services do not know about HTTP, so they can be tested directly. All business errors are sentinel errors in `apperror`, mapped to HTTP status in one place.

---

## 9. Derived Documents (Planned)

- **Technical specification:** folder structure in detail, the full schema, and the API contract (requests and responses)
- **ADRs:** decisions such as `int64` for money, `pgx` vs GORM, and opaque tokens vs JWT
- **Test plan:** scenarios per phase, including concurrency tests
- **Learning notes:** a summary of the Laravel-to-Go concept mapping encountered along the way
- **Comparison:** `comparison.md`, a Laravel vs Go comparison covering code size, transactions, and error handling