<h1 align="center">
  <img src="https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white" alt="Go 1.22+" />
  <br />
  URL Shortener
  <br />
  <img src="https://img.shields.io/badge/Echo-v4%2Fv5-7A8CFF" alt="Echo" />
  <img src="https://img.shields.io/badge/PostgreSQL-15-336791?logo=postgresql&logoColor=white" alt="PostgreSQL" />
  <img src="https://img.shields.io/badge/Redis-7-FF4438?logo=redis&logoColor=white" alt="Redis" />
  <img src="https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white" alt="Docker Compose" />
  <img src="https://img.shields.io/badge/Prometheus-Metrics-E6522C?logo=prometheus&logoColor=white" alt="Prometheus" />
  <img src="https://img.shields.io/badge/Status-Portfolio%20Project-2EA043" alt="Portfolio project" />
</h1>

## The Idea

URL Shortener is a Go-based backend service for shortening long URLs with fast redirects, asynchronous click analytics, Redis-backed caching, and optional per-link monetization via interstitial advertising. It addresses the need for compact, trackable links while keeping redirect latency low and demonstrating production-oriented backend patterns in a clean, portfolio-friendly architecture.

## Features

| Feature | Status |
| --- | --- |
| Short link creation with custom alias and TTL | ✅ |
| Redirect flow with optional interstitial ad page | ✅ |
| Redis cache-aside for low-latency redirects | ✅ |
| Asynchronous click processing through Redis Streams | ✅ |
| Aggregated analytics by country, referrer, device, and day | ✅ |
| Per-link monetization toggle with ad impression tracking | ✅ |
| Rate limiting by IP and API key | ✅ |
| Graceful shutdown for API and worker services | ✅ |
| Prometheus metrics for throughput, latency, and cache hit rate | ✅ |
| Integration testing with testcontainers-go | ✅ |
| Docker Compose and CI/CD-ready deployment setup | ✅ |

## Stack

- Language: Go 1.22+
- Web framework: Echo
- Database: PostgreSQL 15
- Cache / queue: Redis 7
- Metrics: Prometheus
- Infrastructure: Docker Compose
- Testing: Go test, testcontainers-go
- CI/CD: GitHub Actions
- Linting: golangci-lint
- Local tooling: Makefile

## Structure

```text
url-shortener/
├── cmd/
│   └── api/
├── deploy/
├── internal/
│   ├── analytics/
│   ├── app/
│   ├── auth/
│   ├── link/
│   ├── monetization/
│   └── platform/
│       ├── config/
│       └── postgres/
│           └── migration/
└── pkg/
    ├── httpresponse/
    └── shortcode/
```

## Get Started

1. Clone the repository.

```bash
git clone https://github.com/rukiamuq-hard/URL-Shortener.git
cd URL-Shortener
```

2. Configure environment variables by creating a `.env` file or copying the example configuration:

```bash
cp .env.example .env
```

Example (`.env`):

```env
# PostgreSQL Settings (used by Docker Compose and Go app)
POSTGRES_USER=postgres
POSTGRES_PASSWORD=postgres
POSTGRES_DB=url_shortener
POSTGRES_PORT=5432

# Application Settings (for Go app)
HTTPAddr=:8080
PostgresDSN=postgres://postgres:postgres@localhost:5432/url_shortener?sslmode=disable
RedisAddr=localhost:6379
```

3. Start the required infrastructure and run database migrations using the `deploy` Makefile:

```bash
cd deploy
make up
make migrate-up
```

Other available commands in `deploy/`:

```bash
cd deploy
make migrate-status   # Check migration status
make migrate-down     # Rollback migration
make restart          # Restart docker containers
make down             # Stop docker containers
```

4. Run the API service:

```bash
go run ./cmd/api
```

5. Run the background worker:

```bash
go run ./cmd/worker
```

## Usage

Create a short link:

```bash
curl -X POST http://localhost:8080/links \
  -H "Content-Type: application/json" \
  -d '{
    "original_url": "https://example.com/very/long/path",
    "alias": "demo",
    "ttl": 86400,
    "monetization_enabled": false
  }'
```

Redirect to the target URL:

```bash
curl -I http://localhost:8080/demo
```

Get link details:

```bash
curl http://localhost:8080/links/demo
```

Update the monetization flag:

```bash
curl -X PATCH http://localhost:8080/links/demo \
  -H "Content-Type: application/json" \
  -d '{"monetization_enabled": true}'
```

View aggregated stats:

```bash
curl http://localhost:8080/links/demo/stats
```

Retrieve Prometheus metrics:

```bash
curl http://localhost:8080/metrics
```

If a link has `monetization_enabled=true`, the service serves an interstitial HTML page with a countdown and redirect flow before sending the user to the original URL. Click events are produced asynchronously so the redirect response remains fast and non-blocking.
