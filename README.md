<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26.3-00ADD8?logo=go&logoColor=white" alt="Go 1.26.3" />
  <img src="https://img.shields.io/badge/Echo-v5-7A8CFF" alt="Echo v5" />
  <img src="https://img.shields.io/badge/PostgreSQL-15-336791?logo=postgresql&logoColor=white" alt="PostgreSQL 15" />
  <img src="https://img.shields.io/github/languages/top/rukiamuq-hard/URL-Shortener?color=00ADD8" alt="Top language" />
  <img src="https://img.shields.io/github/stars/rukiamuq-hard/URL-Shortener?style=social" alt="GitHub stars" />
  <img src="https://img.shields.io/github/issues/rukiamuq-hard/URL-Shortener" alt="GitHub issues" />
  <img src="https://img.shields.io/github/last-commit/rukiamuq-hard/URL-Shortener" alt="Last commit" />
</p>

# URL Shortener

A small Go HTTP service for creating and redirecting short links. The README describes the functionality present in the repository today; planned features are listed separately below.

## Implemented

- Create a short link with a generated 7-character code.
- Validate destination URLs (only `http` and `https` URLs with a host are accepted).
- Store links in PostgreSQL and retrieve them by code.
- Redirect to a saved destination and return link details.
- Optionally set an expiration duration from 1 second to 6 hours; a background cleanup task periodically removes expired rows.
- Update a link's destination, expiration, or monetization flag, and delete a link. These two routes are protected by JWT middleware.
- Unit tests for link-service behavior using a mock repository.

## Not implemented yet

The repository currently has no Redis integration, click analytics, worker process, interstitial/ad flow, rate limiter, or Prometheus metrics. Custom aliases are not supported: the create handler generates the code itself. The `internal/auth` package has no registered auth routes or token-issuing flow, so this service does not provide a way to obtain JWTs for the protected update/delete endpoints. There is also no executable at `cmd/worker`.

## Stack

- Go version declared by `go.mod`: 1.26.3
- HTTP: Echo v5
- Persistence: PostgreSQL via `database/sql` and pgx
- Tests: Go `testing` and `go.uber.org/mock`

## Repository structure

```text
.
├── cmd/api
├── deploy
├── internal
│   ├── analytics
│   ├── app
│   ├── auth
│   ├── link
│   └── platform
│       ├── config
│       └── postgres
│           └── migration
└── pkg
    ├── httpresponse
    └── shortcode
```

## Run locally

You need Go 1.26.3 and a PostgreSQL instance. Set the environment variables read by the application; `godotenv/autoload` loads a `.env` file from the working directory when present:

```dotenv
HTTPAddr=:8080
PostgresDSN=postgres://postgres:postgres@localhost:5432/url_shortener?sslmode=disable
JWTSecret=replace-with-a-local-secret
```

Create the database, then apply the SQL migrations in `internal/platform/postgres/migration` with [goose](https://github.com/pressly/goose). **Note:** the current `002_init_users.sql` migration contains a trailing comma in the `CREATE TABLE` definition and is invalid PostgreSQL SQL; applying all migrations will fail until that migration is corrected. The user table is not currently used by the API.

Start the API from the repository root:

```bash
go run ./cmd/api
```

The API connects to PostgreSQL on startup and listens on `HTTPAddr`. The configured `deploy/docker-compose.yml` currently expects `cmd/api/.env`; provide that file if you use the compose setup.

## HTTP endpoints

### Create a link

`POST /links` (no authentication)

```bash
curl -X POST http://localhost:8080/links \
  -H 'Content-Type: application/json' \
  -d '{"original_url":"https://example.com/a/long/path","duration":3600}'
```

`duration` is optional and is measured in seconds. The API returns the generated code and expiration time.

### Redirect and retrieve details

Both endpoints are public:

```bash
curl -i http://localhost:8080/Ab3xYz9
curl http://localhost:8080/links/Ab3xYz9
```

### Update or delete a link

`PATCH /links/:code` and `DELETE /links/:code` require a JWT validated with the configured `JWTSecret`. No token-issuing endpoint is implemented in this repository.

```bash
curl -X PATCH http://localhost:8080/links/Ab3xYz9 \
  -H 'Authorization: Bearer <JWT>' \
  -H 'Content-Type: application/json' \
  -d '{"original_url":"https://example.org/updated"}'

curl -X DELETE http://localhost:8080/links/Ab3xYz9 \
  -H 'Authorization: Bearer <JWT>'
```

## CI

GitHub Actions runs on pushes and pull requests targeting `main` (and can be started manually). The workflow uses the Go version from `go.mod`, runs `go test ./...`, and builds all packages with `go build ./...`. It does not currently run database-backed tests or apply migrations.
