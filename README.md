# PubSub Router

A Kafka-backed pub/sub routing system with an HTTP ingest API, gRPC delivery workers, and a web Admin UI.

## Architecture

```
Browser / clients
      │
      ▼
  Ingest API (:8081)  ──► Kafka ──► Delivery worker (:8082) ──► gRPC subscribers
                                         │
                              Admin API (:8080) ◄── Admin UI (embedded SPA)
                              SQLite (config)
```

| Service  | Port | Description |
|----------|------|-------------|
| Admin    | 8080 | REST API + embedded React Admin UI |
| Ingest   | 8081 | HTTP endpoint that publishes messages to Kafka |
| Delivery | 8082 | Kafka consumer that fans out to gRPC subscribers |
| Prometheus | 9090 | Metrics scraping |
| Grafana  | 3000 | Dashboards (admin / admin) |

## Quickstart — run the full stack

**Prerequisites:** Docker and Docker Compose.

```bash
make up    # build images and start everything
make down  # stop and remove containers
```

This starts:
- Kafka (KRaft, single broker)
- Admin service with embedded UI → **http://localhost:8080**
- Ingest service
- Delivery service
- Prometheus → **http://localhost:9090**
- Grafana → **http://localhost:3000** (login: admin / admin)

The Admin UI is served from the admin binary itself — no separate process needed.

## Local development

Run the backend via Docker and the UI via a Vite dev server (hot reload):

```bash
# Terminal 1 — backend + Kafka
docker compose -f deployments/docker-compose.yml --profile e2e up --build -d

# Terminal 2 — UI dev server (proxies /v1/admin and /healthz to :8080)
cd ui && npm install && npm run dev
```

Open **http://localhost:5173** in the browser.

## Build

```bash
# Build UI assets then compile all Go binaries
make build
```

The `make build` target:
1. Runs `npm run build` in `ui/` → produces `ui/dist/`
2. Copies `ui/dist/` into `internal/uiassets/dist/`
3. Compiles `cmd/admin`, `cmd/ingest`, `cmd/delivery` (UI is embedded via `//go:embed`)

## Testing

### Go tests
```bash
make test       # go test ./...
make lint       # go vet ./...
```

### Frontend unit + component tests (Vitest + React Testing Library)
```bash
cd ui && npm run test:run
```

### Frontend e2e tests (Playwright)
Requires the backend to be running:
```bash
docker compose -f deployments/docker-compose.yml --profile e2e up -d
cd ui && npm run test:e2e
```

### Full e2e suite (Go integration tests inside Docker)
```bash
docker compose -f deployments/docker-compose.yml \
  --profile e2e \
  --profile e2e-run \
  up --build --abort-on-container-exit --exit-code-from test-runner
```

### Load tests (stack must be running)

```bash
make loadtest-smoke    # 30 s sanity check at 100 events/s
make loadtest-steady   # 5 m at 2 000 events/s
make loadtest-soak     # 30 m stability run at 1 000 events/s
make loadtest-all      # all three sequentially (~36 m)
```

See [`tests/loadtest/README.md`](tests/loadtest/README.md) for flags, thresholds, and baseline results.

## Frontend dev commands

```bash
cd ui
npm run dev         # dev server at http://localhost:5173
npm run build       # production build → ui/dist/
npm run typecheck   # tsc --noEmit
npm run test        # vitest watch mode
npm run test:run    # vitest single pass (CI)
npm run test:e2e    # Playwright integration tests
```

## API

Base URL: `http://localhost:8080`

| Method | Path | Description |
|--------|------|-------------|
| POST | `/v1/admin/topics` | Create topic |
| GET | `/v1/admin/topics` | List topics |
| GET | `/v1/admin/topics/{id}` | Get topic |
| DELETE | `/v1/admin/topics/{id}` | Delete topic |
| POST | `/v1/admin/subscriptions` | Create subscription |
| GET | `/v1/admin/subscriptions?topic_id=` | List subscriptions |
| GET | `/v1/admin/subscriptions/{id}` | Get subscription |
| PATCH | `/v1/admin/subscriptions/{id}` | Update subscription |
| DELETE | `/v1/admin/subscriptions/{id}` | Delete subscription |
| GET | `/v1/admin/config/version` | Config version |
| POST | `/v1/ingest/{topic}` | Publish a message (port 8081) |
| GET | `/healthz` | Health check |
| GET | `/metrics` | Prometheus metrics |
