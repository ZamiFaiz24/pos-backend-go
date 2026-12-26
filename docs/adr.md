# ADR: Architecture Decisions for the Mini POS Backend (Go)

**Status:** Accepted (early phase)
**References:** PRD section 8, Technical Specification sections 1, 4, and 5

An ADR (Architecture Decision Record) records one decision per entry: its context, the options, the reasons, and the consequences. Accepted entries are not edited. If a decision changes, a new ADR is written that supersedes the old one.

---

## ADR-001: Use Go and PostgreSQL for the port from Laravel

**Status:** Accepted

**Context.** The original project was built with Laravel and SQLite, and was also tested with MySQL and PostgreSQL. The goal of this phase is to learn Go seriously.

**Decision.** The backend is rewritten in Go, and the main database is PostgreSQL.

**Reasons.** PostgreSQL has fully enforced `CHECK` constraints, so `stock >= 0` can be enforced at the database level. The note in the README showed that SQLite and PostgreSQL behave differently here. Go also gives the chance to learn how HTTP servers work, concurrency, and explicit error handling.

**Consequences.** Setup is heavier than SQLite because a database server is needed. This is handled with `docker compose`.

**Alternatives.** Stay with SQLite (weaker database-level constraints), or MySQL (already tried in the Laravel version).

---

## ADR-002: Use chi as the router

**Status:** Accepted

**Context.** Go 1.22 already includes routing patterns in `net/http`. There are also libraries such as chi and Gin.

**Decision.** Use `github.com/go-chi/chi/v5`.

**Reasons.** The middleware model and route grouping in chi are the closest to `routes/api.php` and Laravel middleware, so the transition is easier to understand. It stays compatible with `net/http`, so the code is not locked into a framework.

**Consequences.** One extra dependency. If it is ever dropped, moving to the built-in `net/http` is not hard, because the handlers remain `http.Handler`.

**Alternatives.** The built-in `net/http` (fewer abstractions), or Gin and Echo (more built-in features, but a different style).

---

## ADR-003: Authentication with an opaque token similar to Sanctum

**Status:** Accepted

**Context.** Clients (for example Postman) need to log in and send a token with every protected request.

**Decision.** The token is a random string. The client receives the plain value, while the database stores only the SHA-256 hash of that token, in the `personal_access_tokens` table. Logout deletes the row of the token that was used.

**Reasons.** It is simple and easy to revoke: just delete the row in the database. The pattern is the same as Sanctum, so the concepts can be compared directly. If the database leaks, the plain tokens are not exposed.

**Consequences.** Every protected request needs one database query to validate the token. This is acceptable for the scale of this project.

**Alternatives.** JWT (no database query needed, but revoking tokens becomes more complicated).

---

## ADR-004: Access the database with pgx and plain SQL, without an ORM

**Status:** Accepted

**Context.** Laravel uses Eloquent. In Go there are several options: an ORM such as GORM, or a driver with plain SQL.

**Decision.** Use `github.com/jackc/pgx/v5` with `pgxpool`, and write SQL directly in the `repository` package.

**Reasons.** Transaction logic and `SELECT ... FOR UPDATE` are the core of this project. With plain SQL, the way locks and transactions work stays visible and is not hidden behind an abstraction. This matches the learning goal.

**Consequences.** More SQL is written by hand, including mapping query results to structs. Repeated queries can be cleaned up later with `sqlc` if needed.

**Alternatives.** GORM (faster for basic CRUD, but it hides the SQL that this project is meant to teach).

---

## ADR-005: Store money as integer cents

**Status:** Accepted

**Context.** Laravel uses `decimal(10,2)`. Go has no built-in decimal type, and `float64` is not safe for money because of rounding issues.

**Decision.** In the database, all money values are stored as `BIGINT` in cents, with column names ending in `_cents`. In Go code, the values use `int64`.

**Reasons.** Integers have no rounding issues. Calculating subtotals and totals becomes simple integer multiplication and addition. This is also the same approach as the `toCents` helper in the Laravel `SaleService`.

**Consequences.** Every conversion to display or to the API needs formatting. In the API, values are sent as decimal strings, see ADR-007.

**Alternatives.** `shopspring/decimal` (more complete, but adds a dependency and complexity for a simple need).

---

## ADR-006: Guard stock at two layers, service and database

**Status:** Accepted

**Context.** The README of the Laravel version noted that `unsignedInteger` is not consistent across SQLite, MySQL, and PostgreSQL. Stock must never be negative, and this rule must hold even with parallel requests.

**Decision.** The first layer is a check in `SaleService` using `SELECT ... FOR UPDATE` before stock is reduced. The second layer is `CHECK (stock >= 0)` on the `products` table.

**Reasons.** The first layer gives clear error messages to the client. The second layer is a safety net: if there is a bug in the service, the database still rejects the update. In PostgreSQL, this constraint is fully enforced.

**Consequences.** Stock logic lives in two places. This is intentional, and tests must confirm that both stay consistent.

**Alternatives.** Only in the service (as in Laravel on SQLite), or only in the database (less clear error messages).

---

## ADR-007: API conventions follow Laravel, with four adjustments

**Status:** Accepted

**Context.** Existing clients (the Postman collection from the Laravel version) depend on specific response shapes. Keeping the same contract makes it easier to compare the two versions.

**Decision.** Prefix `/api`, the `{"message", "data"}` structure for success responses, and `{"message"}` for errors. Four adjustments:

1. **Prices are sent as decimal strings**, for example `"18000.00"`. In the database they remain integer cents (ADR-005). Reason: avoids floats on the client and stays similar to the Laravel version.
2. **Pagination uses a simplified `data` and `meta` shape**, without `links`. Reason: Laravel's full shape is more than this project needs. It can be added later if necessary.
3. **Validation errors use `errors` per field**, as in Laravel. Reason: the client can show messages next to each input.
4. **Foreign key violations return `409 Conflict`**, not 422 or 500. Reason: the client can distinguish "the data is still in use" from "the input is wrong".

**Consequences.** Clients written for the Laravel version need small changes for prices and pagination. These changes are documented in the technical specification.

---

## ADR-008: No restock endpoint in the early phase

**Status:** Accepted

**Context.** The Laravel version noted the same limitation: stock can only increase through the seeder and decrease through sales.

**Decision.** This phase has no restock or stock correction endpoint. The `stock` field is also not accepted in `PUT /api/products/{id}`.

**Reasons.** Keeps the scope small and the same as the Laravel version, so the comparison between the two is fair. Every stock change still goes through a tracked process.

**Consequences.** Stock cannot be corrected through the API until a later phase. For practice, data can be reset through the seeder.

**Revisit.** Reconsidered after G4 is complete, if a restock feature using `stock_movements` of type `in` is wanted.

---

## ADR-009: Handlers call repositories directly for master data CRUD

**Status:** Accepted

**Context.** The original specification assumed a service layer for every feature. During G2, it became clear that CRUD for categories, suppliers, and products has no business logic in the middle. A service would only forward calls to the repository.

**Decision.** For master data CRUD, handlers call repositories directly. The service layer is used only for flows that have business rules: login and sales.

**Reasons.** Avoids an empty layer that adds code without value. Validation rules stay in the handler (through struct tags and `parseProductInput`), and the real business rules (stock and transactions) stay in the service.

**Consequences.** If CRUD later needs extra logic, for example a notification or cross-entity check, that logic moves into a service. The change stays local.

**Alternatives.** A service for every feature. More uniform, but adds code that only forwards calls.

---

## ADR-010: Store prices as integer cents, converted in one place

**Status:** Accepted

**Context.** Prices are sent as decimal strings in the API and stored as `BIGINT` in the database. If conversion were scattered across handlers, behavior could drift between endpoints.

**Decision.** Conversion lives in the `internal/money` package, with two functions: `ParseCents` (string to cents) and `FormatCents` (cents to string). Accepted input is a number with at most two decimal digits, and at most 99999999.99.

**Reasons.** One place for validation and conversion keeps behavior consistent across endpoints. The regex in `ParseCents` rejects formats such as `1,000` or `Rp 1000` before they reach the database.

**Consequences.** Clients must use a dot as the decimal separator. Other formats are rejected with `422`.

---

## ADR-011: Translate database errors into field-level validation messages

**Status:** Accepted

**Context.** The database returns generic errors identified by SQLSTATE codes. Clients need messages that point to a specific field, not raw PostgreSQL messages.

**Decision.** Database errors are translated in the repository, not in the handler. `23505` (unique violation) becomes `422` with the message attached to the affected field. `23503` (foreign key violation) becomes `422` when input references missing data, and `409` when a delete is blocked because data is still in use.

**Reasons.** The repository knows which constraint was violated, so it can name the correct field. The handler does not need to know SQLSTATE codes.

**Consequences.** Constraint names must follow PostgreSQL's default pattern (`<table>_<column>_fkey` or `<table>_<column>_key`). If a constraint is renamed in a migration, the mapping in the repository must be updated too.

---

## ADR-012: Insufficient stock is a typed error, not a sentinel

**Status:** Accepted

**Context.** The sales flow rejects an item when its stock is lower than the requested quantity. The response must name the product, for example "Insufficient stock for product: Teh Botol." A sentinel error such as `ErrInsufficientStock` can only carry a fixed message, so the product name would be lost, or the service would have to build the message as a string.

**Decision.** `InsufficientStockError` is a struct type in `internal/apperror` with a `Product` field. The service returns it, and the handler detects it with `errors.As` and formats the message.

**Reasons.** The error keeps the data it needs (the product name) without the service knowing anything about HTTP or message wording. The handler decides how the message is shown, which matches the existing `ValidationError` pattern. Callers can still match it with `errors.As`, the same way they match `ValidationError`.

**Consequences.** Other sentinel errors (`ErrNotFound`, `ErrConflict`, `ErrEmptySale`) remain sentinels, because they have no data to carry. Mixing the two styles is intentional: use a struct when the error needs context, and a sentinel when it does not.

**Alternatives.** A sentinel error with the product name built by the caller using `fmt.Errorf("%w: %s", ErrInsufficientStock, name)`. This also works with `errors.Is`, but the status mapping then depends on string formatting or unwrapping order, which is harder to read.