# POS Backend (Go)

A Mini POS and inventory backend, rewritten in Go from an earlier Laravel version. It covers master data (categories, suppliers, products), token authentication with role-based access, and sales with transactional stock updates.

The project was built to learn Go seriously, using a domain that was already well understood. The Laravel version is kept as a reference: https://github.com/ZamiFaiz24/laravel-mini-pos-backend-lab

## Documentation

- [PRD](docs/prd.md): goals, scope, flows, and business rules
- [Technical specification](docs/technical-spec.md): stack, folder structure, database schema, and API contract
- [ADRs](docs/adr.md): architecture decisions and their reasons
- [Comparison](docs/comparison.md): Laravel vs Go, covering code size, transactions, and error handling

## Stack

- Go 1.22 or newer
- PostgreSQL 16
- [chi](https://github.com/go-chi/chi) for routing
- [pgx](https://github.com/jackc/pgx) for database access, with plain SQL
- [golang-migrate](https://github.com/golang-migrate/migrate) for schema migrations

## Prerequisites

1. **Go 1.22 or newer.** Check with `go version`.
2. **PostgreSQL 16.** Check with `psql --version` or pgAdmin.
3. **golang-migrate CLI.** Install it with:
   ```bash
   go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
   ```

### Put Go binaries on your PATH (Windows)

`migrate` is installed to `$(go env GOPATH)/bin`. On Windows, that is usually `C:\Users\<you>\go\bin`. Add it once:

1. Open **Edit the system environment variables**, then **Environment Variables**.
2. Under **User variables**, select **Path**, then **Edit**, then **New**.
3. Add `C:\Users\<you>\go\bin` (replace `<you>` with your Windows user name).
4. Open a new terminal and run `migrate -version`.

## Database setup

Create the user and both databases with pgAdmin, or with `psql`:

```sql
CREATE USER pos WITH PASSWORD 'pos';
CREATE DATABASE pos OWNER pos;
CREATE DATABASE pos_test OWNER pos;
```

- `pos` is for development and manual testing.
- `pos_test` is for the automated tests, which reset its tables before every test.

Keeping them separate means running the tests never wipes development data.

## Configuration

Copy the example file and adjust the password if you used a different one:

```bash
cp .env.example .env
```

| Variable | Purpose |
|---|---|
| `APP_ENV` | `local` for development |
| `APP_PORT` | HTTP port, default `8080` |
| `DATABASE_URL` | Connection string for the development database |
| `TEST_DATABASE_URL` | Connection string for the test database |

`.env` is ignored by Git and must never be committed. `.env.example` is the only file that belongs in the repository.

## Running the project

Commands below use Git Bash. Load the variables from `.env` once per terminal:

```bash
export $(grep -v '^#' .env | xargs)
```

### 1. Run migrations

```bash
migrate -path migrations -database "$DATABASE_URL" up
```

Run the same command with `"$TEST_DATABASE_URL"` to migrate the test database too.

To roll back the last migration:

```bash
migrate -path migrations -database "$DATABASE_URL" down 1
```

### 2. Seed initial data

```bash
go run ./cmd/seed
```

The seeder is safe to run more than once. It creates:

- Users: `admin@example.com` (admin) and `cashier@example.com` (cashier), both with password `password`
- Categories, one supplier, and three products

The seeder is for local development only. The passwords are not suitable for any real environment.

### 3. Start the API

```bash
go run ./cmd/api
```

Check that it is running:

```bash
curl http://localhost:8080/health
```

Expected response: `{"database":"up","status":"ok"}`

## API overview

All routes use the `/api` prefix. Protected routes require `Authorization: Bearer {token}`.

| Method | Path | Access |
|---|---|---|
| POST | `/api/login` | Public |
| POST | `/api/logout` | Logged in |
| GET | `/api/user` | Logged in |
| GET, POST, PUT, DELETE | `/api/categories` | Read is public, write requires admin |
| GET, POST, PUT, DELETE | `/api/suppliers` | Read is public, write requires admin |
| GET, POST, PUT, DELETE | `/api/products` | Read is public, write requires admin |
| POST | `/api/sales` | Logged in (admin or cashier) |

Login example:

```bash
curl -X POST http://localhost:8080/api/login \
  -H "Content-Type: application/json" \
  -d '{"email":"admin@example.com","password":"password"}'
```

The response contains a `token` in the form `{id}|{64 characters}`. Use it as the bearer token in later requests.

Prices are sent as decimal strings, for example `"4000.50"`. They are stored as integer cents in the database.

## Running the tests

```bash
go test ./tests/ -v -count=1
```

The tests use `TEST_DATABASE_URL`, reset the tables before each test, and seed their own data. They do not touch the development database.

The `-count=1` flag disables the test cache, so the tests always run against the database.

## Manual testing with Bruno

The `bruno/` folder contains a collection for [Bruno](https://www.usebruno.com/), organized in four folders that run in order:

1. `01 Auth`: login, `/me`, logout
2. `02 Categories`: CRUD, role checks, validation, and delete protection
3. `03 Products`: CRUD, duplicate SKU, and the rule that stock cannot be changed through update
4. `04 Sales`: a valid sale, insufficient stock, and a request without a token

To use it:

1. Open Bruno, then **Open Collection**, and select the `bruno/` folder.
2. Select the `local` environment. Its `baseUrl` is `http://localhost:8080`.
3. Make sure the API is running and the database is seeded.
4. Run the folders in order, starting with `01 Auth`. Tokens are saved to the environment by the login requests.

Running the collection changes data in the development database. To start from a clean state, truncate the tables and run the seeder again. Stock for product 2 decreases by 2 after each successful sale.

## Project structure

```
cmd/
  api/        entry point for the HTTP server
  seed/       seeder for initial data
internal/
  apperror/   sentinel and typed errors
  auth/       token generation, hashing, and request context
  config/     configuration from environment variables
  database/   connection pool
  dto/        request and response structs
  handler/    HTTP handlers and response helpers
  middleware/ authentication and role checks
  model/      domain structs
  money/      conversion between decimal strings and cents
  repository/ SQL queries and transaction helper
  router/     route registration
  service/    business flows: login and sales
migrations/   SQL migrations, one table per file
tests/        integration tests
bruno/        manual API collection
docs/         PRD, technical spec, ADRs, and comparison
```

## Troubleshooting

- **`password authentication failed`**: the user or password in `.env` does not match the one created in pgAdmin.
- **`database "pos" does not exist`**: create the database in pgAdmin, or re-run the database setup SQL.
- **`migrate: command not found`**: add `C:\Users\<you>\go\bin` to PATH, then open a new terminal.
- **`bind: Only one usage of each socket address`**: another process is already using port 8080. Stop it, or change `APP_PORT`.
- **Tests fail with `TEST_DATABASE_URL is not set`**: run `export $(grep -v '^#' .env | xargs)` in the same terminal, or set the variable before running `go test`.