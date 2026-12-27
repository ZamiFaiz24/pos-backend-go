# Comparison: Laravel vs Go (Mini POS Backend)

**Status:** Final
**Phase:** G5 (optional reflection)
**References:** PRD section 7 (G5), ADR-001 to ADR-012

This document compares the two implementations of the same Mini POS backend. The goal is to record what changed when the project moved from Laravel to Go, based on code and on the experience of building it.

---

## 1. Method

Line counts were taken with `wc -l` for Laravel and with `Measure-Object -Line` for Go. Both count every line, including blank lines and comments, so the numbers are a rough size indicator, not a measure of complexity.

The two projects are not split in exactly the same way. Laravel's framework (routing, auth, validation, ORM) lives in `vendor/` and is not counted. Go's equivalents (router setup, token handling, config, database pool) are part of the project and are counted. The numbers below compare what each team writes by hand.

---

## 2. Size

| Area | Laravel | Go | Notes |
|---|---|---|---|
| Application code | 1606 (`app/`) | 1666 (`internal/`) | Go also contains config, token helpers, money conversion, and error types that Laravel gets from the framework |
| Entry point and wiring | 145 (`routes/api.php`) | 148 (`cmd/`, includes seeder) | Go's router is in `internal/router` and counted under `internal/` |
| Controllers and handlers | 730 | 588 (`internal/handler`) | Go handlers are shorter per endpoint, but each response is written out |
| Services | 95 (`SaleService`) | 155 (`internal/service`) | Go service includes login and sales |
| Repositories and data access | Eloquent (no separate layer) | 498 (`internal/repository`) | Largest difference: Go writes SQL and scan code by hand |
| Requests and DTOs | 304 (`app/Http/Requests`) | 88 (`internal/dto`) | Laravel validation rules are short; Go puts validation in struct tags |
| Resources and models | 165 (`app/Http/Resources`) | 56 (`internal/model`) | Laravel resources format output; Go DTOs do the same job |
| Middleware | Framework and `app/Http/Middleware` | 49 (`internal/middleware`) | |
| Migrations | 401 (PHP files) | 87 (SQL files) | Laravel migrations are PHP schema builders; Go uses plain SQL |
| Tests | 612 | 634 | Both cover CRUD, validation, auth, and sales |

**Summary.** The application code is about the same size. Go writes more code for CRUD, but less code for the parts that would otherwise depend on framework magic: migrations are shorter, and the sales logic is explicit. The biggest cost in Go is the repository layer, because every query and every `Scan` is written by hand.

---

## 3. Transactions and Locking

### Laravel

```php
DB::transaction(function () use ($cashier, $items) {
    // ... lockForUpdate() on each product
    throw new RuntimeException(...); // rolls back the whole transaction
});
```

- `DB::transaction` rolls back automatically when an exception is thrown.
- `lockForUpdate()` is a query-builder method. It is short and readable.
- The stock error is a `RuntimeException`, caught in the controller and turned into a 422.

**Strength:** the transaction block is compact, and rollback needs no explicit code.

**Weakness:** the rule "throw this exception, the controller catches it, the response becomes 422" spans two files. To understand what happens on failure, you have to read both.

### Go

```go
err := repository.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
    product, err := s.sales.LockProduct(ctx, tx, line.ProductID) // SELECT ... FOR UPDATE
    if err != nil { return err }
    // ...
})
```

- `WithTx` commits only when the function returns `nil`. `defer tx.Rollback` is a no-op after commit.
- The lock is written as SQL in the repository, so the exact locking behavior is visible.
- Errors are returned up the call stack and mapped to HTTP status in one place (`writeError`).

**Strength:** every step that can fail is visible, and the lock order is an explicit line of code (`sort.Slice` by `product_id`).

**Weakness:** more lines for the same operations, and the developer must remember to return errors at every step.

**Learning:** the Go version made the sorted-lock rule (avoiding deadlocks) something that had to be written down and tested. In Laravel, the same rule was never part of the code, so it was never discussed.

---

## 4. Error Handling

### Laravel

Errors from validation, the database, and business logic reach the response through framework handlers and custom exceptions. Constraint violations (such as a duplicate SKU) are usually reported as generic database errors unless the developer catches them explicitly.

### Go

Every error is a value, and mapping to HTTP is explicit:

- Typed errors (`ValidationError`, `InsufficientStockError`) carry data such as field names and product names (ADR-012).
- Sentinel errors (`ErrNotFound`, `ErrConflict`, `ErrForbidden`) carry a category.
- Database errors are translated in the repository (ADR-011). `23505` (unique) becomes a 422 on the affected field, and `23503` (foreign key) becomes a 422 for invalid input or a 409 when deletion is blocked.

**Result:** the test suite checks the exact field name in each validation error (for example `sku`, `contact_info`, `product_id`). That was not verified as systematically in the Laravel project.

---

## 5. Things That Were Harder in Go

- **Scanning rows.** Every query lists its columns twice: once in SQL and once in `Scan`. A column change needs edits in both places.
- **Nullable columns.** `supplier_id` is nullable, so the model uses pointers (`*int64`, `*string`) and the response builder checks for `nil`.
- **Decimal money.** Go has no built-in decimal. The `money` package (ADR-010) handles conversion, and a regex rejects invalid formats.
- **Validator tag names.** By default, the validator reports Go field names. The project registers the `json` tag name so errors show `product_id` instead of `ProductID` (found during G4).
- **Dependencies on test order.** Tests reset the database and rely on fixed IDs from `RESTART IDENTITY`. This is simple, but it means a test that forgets to reset will fail in confusing ways.

## 6. Things That Were Easier in Go

- **Explicit SQL.** Locking, transactions, and indexes are visible. There was no need to learn ORM behavior to understand what runs in the database.
- **Compile-time checks.** Unused imports and wrong types are caught before running. Several small errors (such as a missing import) were found this way.
- **Single binary.** The API and seeder are compiled programs with no runtime dependencies beyond the database.
- **Test speed.** The full suite runs in about 10 seconds against a real PostgreSQL database, with no framework boot cost per test.

---

## 7. Conclusions

1. For this project, Go and Laravel produce similar amounts of application code. The difference is where the code lives: Laravel hides data access and wiring in the framework, while Go writes them out.
2. The transaction and locking logic is easier to reason about in Go, because every step is visible. This matters most for the sales flow.
3. Error handling in Go takes more effort up front, but makes the mapping from database errors to user messages explicit and testable.
4. Laravel is faster for CRUD-heavy work. Go is better when the rules around data access must be visible and controlled.
5. The most useful lesson was not the language itself, but the habit of writing decisions down (ADRs), testing each rule, and committing in small steps.

---

## 8. Open Questions for Future Work

- Would a query generator such as `sqlc` reduce the repository code without hiding SQL? (See ADR-004.)
- Should token expiry be added? Current tokens last until logout, as in Sanctum's default.
- Does the concurrency test fail without `FOR UPDATE`? It has not been verified that the test would catch the missing lock.
