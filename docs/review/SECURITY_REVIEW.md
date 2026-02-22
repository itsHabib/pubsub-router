# /docs/review/SECURITY_REVIEW.md -- Security Review

> Following `/docs/TEMPLATE.md` verbatim.
> - Start in **PLAN MODE**.
> - **No code**.
> - Keep the "Tighten the plan..." section to **4-9 tasks**.
> - End with **READY FOR APPROVAL**.

---

## You are in PLAN MODE.

### Project
I want to do a **Kafka-backed Pub/Sub Router with Admin UI**.

**Goal:** build a **message routing system** in which we **accept generic event envelopes via HTTP, route them through Kafka topics, and deliver them to subscriber endpoints (gRPC) with retries, DLQ, and full observability -- all manageable through an Admin UI and API**.

### Role + Scope (fill in)
- **Role:** Security Reviewer
- **Scope:** Cross-cutting security review of all services (Admin, Ingest, Delivery), transport security, input validation, auth/authz, secrets handling, tenant isolation, abuse vectors, and auditability. I do NOT own implementation of any service; I only produce this review document.
- **File you will write:** `/docs/review/SECURITY_REVIEW.md`
- **No-touch zones:** do not edit any source files; do not write code.

---

## What Is Working Well

1. **Parameterized SQL everywhere.** The SQLite store (`internal/admin/store.go`) uses `?` placeholders for all queries -- no string interpolation in SQL. This eliminates SQL injection risk.

2. **Input validation at the boundary.** Both the Admin API (`internal/admin/validation.go`) and Ingest API (`internal/ingest/validation.go`) validate inputs before processing. Topic/subscription names are regex-constrained, retry fields are range-checked, filter entries are size-bounded.

3. **Request body size limits.** The Ingest service applies `http.MaxBytesReader` with a 2 MB cap (`internal/ingest/handler.go:105`), and further validates payload size against the 1 MB application limit. This limits trivial request-body-based resource exhaustion.

4. **Structured logging with `slog`.** All services use Go's structured logger, which avoids log injection via format strings. Sensitive data does not appear to be logged (no passwords, tokens, or raw payloads in log statements).

5. **Consistent error response format.** All HTTP error responses use a structured `{error, message, details}` JSON envelope. Internal error details are not leaked to callers -- 500 errors return generic `INTERNAL_ERROR`.

6. **Foreign key integrity in SQLite.** The store opens SQLite with `_foreign_keys=on`, preventing orphaned subscriptions. Topic deletion is further guarded by an explicit `TopicHasSubscriptions` check.

7. **Kafka auto-create disabled.** `docker-compose.yml` sets `KAFKA_AUTO_CREATE_TOPICS_ENABLE: "false"`, forcing topic creation through the admin API path only.

8. **Graceful shutdown.** All three services handle SIGINT/SIGTERM and perform a controlled shutdown with a 10-second timeout.

---

## Top Issues / Risks / Complexity Hotspots

### S1 (Critical): No Authentication or Authorization on Any API

**Location:** All services -- `internal/admin/handler.go`, `internal/ingest/handler.go`, `internal/delivery/server.go`

**Finding:** Every Admin API endpoint (create/delete topics, create/update/delete subscriptions), the Ingest publish endpoint, the config version endpoint, health checks, metrics, and pprof debug endpoints are completely unauthenticated. Any network-reachable client can:
- Create or delete Kafka topics and subscriptions.
- Publish arbitrary events to any topic.
- Read the full subscription config (including gRPC target endpoints).
- Trigger profiling via pprof (CPU, heap, goroutine dumps).

**Impact:** In any environment beyond a single developer's laptop, this is a complete compromise of the data plane and control plane.

**Note:** ARCH.md explicitly states "No authentication/authorization (add in v2)." This is acceptable for a local-only MVP but must be tracked as a P0 for any networked deployment.

---

### S2 (High): pprof Endpoints Exposed and Enabled by Default in Docker

**Location:** `cmd/admin/main.go:53-59`, `cmd/ingest/main.go:51-57`, `cmd/delivery/main.go:65-71`, `deployments/docker-compose.yml` (all services set `PPROF_ENABLED: "true"`)

**Finding:** pprof endpoints (`/debug/pprof/profile`, `/debug/pprof/trace`, etc.) are enabled by default in the docker-compose configuration. These endpoints:
- Allow extraction of a CPU profile (revealing code paths and potentially sensitive string constants).
- Can dump goroutine stacks (exposing internal state, subscription targets, connection strings).
- `/debug/pprof/profile` blocks for 30 seconds by default and consumes significant CPU -- trivial DoS vector.

**Impact:** Information disclosure and denial of service. Even without auth, these should not be on the main serving port.

---

### S3 (High): `grpcs://` Scheme Accepted but TLS Not Implemented

**Location:** `internal/delivery/grpcclient.go:75-82`

**Finding:** The `parseTarget` function strips both `grpc://` and `grpcs://` prefixes, then always dials with `insecure.NewCredentials()`. A subscription configured with `grpcs://` will silently connect over plaintext. Users who expect TLS protection get none.

**Impact:** False sense of security. Events containing sensitive payloads would be transmitted in cleartext despite the user's explicit `grpcs://` scheme indicating they expect encryption.

---

### S4 (High): All Inter-Service Communication is Plaintext HTTP

**Location:** `internal/ingest/config_poller.go`, `internal/delivery/cache.go`, `deployments/docker-compose.yml`

**Finding:** Ingest and Delivery services poll the Admin API over plain HTTP (`ADMIN_SERVICE_URL: http://admin:8080`). Kafka connections use `PLAINTEXT` listeners. No TLS anywhere in the stack.

**Impact:** In a shared network or multi-host deployment, any network observer can read all config data (subscription targets, topic names) and all event payloads in transit. Acceptable for local docker-compose; unacceptable for production.

---

### S5 (High): No Rate Limiting on Any Endpoint

**Location:** All HTTP handlers across all services.

**Finding:** There is no rate limiting, request throttling, or concurrency limiting on any endpoint. The `ingest_inflight_requests` gauge is tracked but never used to reject requests.

**Abuse scenarios:**
- An attacker publishes millions of events to a topic, filling Kafka and triggering excessive delivery attempts.
- Repeated topic/subscription creation could exhaust SQLite or Kafka resources.
- Unrestricted access to list endpoints could be used to enumerate all system configuration.

---

### S6 (Medium): Admin API Update Uses Untyped `map[string]any` Patch

**Location:** `internal/admin/handler.go:274-314`, `internal/admin/store.go:219-275`

**Finding:** The PATCH endpoint deserializes the request body into `map[string]any` and then applies type assertions (e.g., `v.(bool)`, `v.(string)`) without checking assertion success. If a client sends `"enabled": "yes"` instead of `"enabled": true`, the assertion `v.(bool)` will panic, crashing the request handler and returning a 500 to the client.

Specifically:
- `store.go:252`: `existing.DLQEnabled = v.(bool)` -- panics if not bool.
- `store.go:255`: `existing.Enabled = v.(bool)` -- panics if not bool.
- `store.go:234`: `existing.TargetEndpoint = v.(string)` -- panics if not string.
- `store.go:236`: `existing.TargetMethod = v.(string)` -- panics if not string.

**Impact:** Any caller can crash individual request handlers by sending malformed PATCH payloads. While Go recovers panics per-goroutine in `net/http`, this still produces noisy 500 errors and is a correctness bug.

---

### S7 (Medium): Hardcoded Kafka Cluster ID in docker-compose

**Location:** `deployments/docker-compose.yml:14`

**Finding:** The Kafka CLUSTER_ID is hardcoded to `"4L6g3nShT-eMCtK--X86sw"`. While not a direct vulnerability in a local dev setup, this is a well-known antipattern. If this compose file is ever used in a non-dev context, the fixed cluster ID could conflict with other clusters or be targeted by attackers who recognize it.

---

### S8 (Medium): Grafana Admin Password Hardcoded

**Location:** `deployments/docker-compose.yml:176`

**Finding:** `GF_SECURITY_ADMIN_PASSWORD: admin` and `GF_AUTH_ANONYMOUS_ENABLED: "true"`. The Grafana instance has a default admin password and anonymous access enabled. Anyone who can reach port 3000 has full Grafana admin access.

**Impact:** Low in local-only dev. Medium if docker-compose is ever port-forwarded or exposed.

---

### S9 (Medium): DLQ Topic Auto-Creation Bypasses Admin Control

**Location:** `internal/delivery/dlq.go:49-55`

**Finding:** The DLQ writer auto-creates DLQ Kafka topics directly, bypassing the Admin API's topic management entirely. The `createdTopics` map is not persistent and not thread-safe (plain `map[string]bool` read/written without locks in `Write`, which is called from consumer goroutines).

**Impact:**
- DLQ topics are created outside the admin API, so they don't appear in the admin topic list and aren't subject to the same validation or lifecycle management.
- The `createdTopics` map has a data race: multiple consumer goroutines calling `Write` concurrently can race on reads/writes to this map.

---

### S10 (Low): No Request Timeout on Admin HTTP Server

**Location:** `cmd/admin/main.go:62-65`

**Finding:** The `http.Server` for the admin service sets no `ReadTimeout`, `WriteTimeout`, or `ReadHeaderTimeout`. A slow client can hold connections open indefinitely, exhausting file descriptors.

**Impact:** Low-severity DoS. The same applies to ingest and delivery HTTP servers.

---

### S11 (Low): Config Version Increment Is Not Atomic with Mutations

**Location:** `internal/admin/handler.go:102-104` (and similar in every mutation handler)

**Finding:** After a successful mutation (e.g., `CreateTopic`), the handler calls `IncrConfigVersion` as a separate operation. If `IncrConfigVersion` fails, the mutation is committed but downstream services won't be notified of the change until the next mutation succeeds. The error is logged but swallowed.

**Impact:** Configuration staleness. Not a direct security issue but could cause a disabled subscription to continue receiving events for longer than expected.

---

## Simplification Opportunities

1. **Remove `grpcs://` support until TLS is implemented.** Instead of silently stripping the scheme and connecting insecurely, reject `grpcs://` endpoints at validation time with a clear error message. This is one line of validation change and eliminates a false-security trap.

2. **Use typed patch structs instead of `map[string]any`.** Replace the PATCH handler's generic map deserialization with a struct using pointer fields (like `SubscriptionCreateRequest` already does). This eliminates panic risk from type assertions and simplifies validation.

3. **Move pprof to a separate listener.** Instead of conditionally registering pprof on the main mux, start pprof on a separate internal-only port (e.g., `:6060`). This is a standard Go practice and requires about 10 lines of code per service.

4. **Wrap DLQ topic creation with a mutex.** The `createdTopics` map access in `dlq.go` needs synchronization. A simple `sync.Mutex` eliminates the data race.

---

## Suggested Changes Prioritized P0/P1/P2

### P0 -- Must Fix Before Any Non-Local Deployment

| # | Issue | Suggested Change |
|---|-------|-----------------|
| P0-1 | No auth (S1) | Add a shared-secret API key via `Authorization: Bearer <token>` header, checked by middleware on all admin and ingest endpoints. Token loaded from env var `API_AUTH_TOKEN`. This is not a full auth system but gates access. |
| P0-2 | pprof on main port (S2) | Move pprof to a dedicated internal listener (`:6060`) not exposed in docker-compose port mappings. Set `PPROF_ENABLED` to `"false"` by default. |
| P0-3 | `grpcs://` silently downgraded (S3) | Reject `grpcs://` endpoints in `ValidateSubscriptionCreate` and `ValidateSubscriptionPatch` with error "grpcs:// is not yet supported; use grpc://". Remove `grpcs://` handling from `parseTarget`. |

### P1 -- Should Fix Soon

| # | Issue | Suggested Change |
|---|-------|-----------------|
| P1-1 | PATCH type assertion panics (S6) | Replace `map[string]any` deserialization with a `SubscriptionPatchRequest` struct using pointer fields. Validate types at deserialization time. |
| P1-2 | DLQ map data race (S9) | Add `sync.Mutex` to `DLQWriter` protecting `createdTopics`. |
| P1-3 | No HTTP server timeouts (S10) | Set `ReadHeaderTimeout: 10s`, `ReadTimeout: 30s`, `WriteTimeout: 60s`, `IdleTimeout: 120s` on all `http.Server` instances. |
| P1-4 | No rate limiting (S5) | Add a simple token-bucket middleware (stdlib-only, no external deps) on the ingest `POST /v1/events` endpoint. Start with a configurable per-topic limit via env var. |

### P2 -- Track for Later

| # | Issue | Suggested Change |
|---|-------|-----------------|
| P2-1 | All transport is plaintext (S4) | Add TLS support to inter-service HTTP and Kafka connections. Requires cert management; defer to k8s deployment phase. |
| P2-2 | Grafana default creds (S8) | Change to a randomly generated password stored in a `.env` file, disable anonymous access by default. |
| P2-3 | Kafka cluster ID hardcoded (S7) | Generate dynamically or document that it must be changed for non-dev use. |
| P2-4 | Config version not atomic (S11) | Wrap mutation + version increment in a single SQLite transaction. |
| P2-5 | Audit logging | Add structured audit log entries for all admin mutations (create/update/delete topics and subscriptions) including caller identity (once auth exists). |

---

## Verification Plan for Each Major Suggestion

### P0-1: API Key Auth Middleware
- **Verify:** Start services with `API_AUTH_TOKEN=test-secret`. Confirm `curl http://localhost:8080/v1/admin/topics` returns 401. Confirm `curl -H "Authorization: Bearer test-secret" http://localhost:8080/v1/admin/topics` returns 200. Confirm healthz and metrics remain accessible without auth.
- **Automated:** Add handler_test.go cases for missing/invalid/valid auth headers.

### P0-2: pprof Isolation
- **Verify:** Start admin service with `PPROF_ENABLED=true`. Confirm `curl http://localhost:8080/debug/pprof/` returns 404. Confirm `curl http://localhost:6060/debug/pprof/` returns 200. Confirm docker-compose does not map port 6060.
- **Automated:** Integration test asserting 404 on main port for pprof paths.

### P0-3: Reject grpcs://
- **Verify:** `curl -X POST .../subscriptions` with `target_endpoint: "grpcs://..."` returns 400 with clear error. Existing `grpc://` endpoints continue to work.
- **Automated:** Add validation_test.go case.

### P1-1: Typed Patch Struct
- **Verify:** Send `PATCH /v1/admin/subscriptions/{id}` with `{"enabled": "yes"}` -- should return 400 (not 500). Send `{"enabled": true}` -- should return 200.
- **Automated:** handler_test.go cases for malformed PATCH payloads.

### P1-2: DLQ Mutex
- **Verify:** `go test -race ./internal/delivery/...` passes with no race warnings on DLQ paths.
- **Automated:** Existing test suite with race detector enabled.

### P1-3: HTTP Timeouts
- **Verify:** Inspect `http.Server` configuration in code. Optionally: use `nc` to open a connection and hold it, confirm it is closed after timeout.

### P1-4: Rate Limiting
- **Verify:** Set `INGEST_RATE_LIMIT=100` env var. Send 200 requests in 1 second. Confirm ~100 succeed and ~100 return 429 Too Many Requests.
- **Automated:** Benchmark test asserting rate limit enforcement.

---

## Risk of Making Each Change

| Change | Risk | Mitigation |
|--------|------|------------|
| P0-1: Auth middleware | Medium -- all existing API callers (UI, test scripts, polling services) must pass the token. Polling services (ingest, delivery) need the token in their config. | Add `API_AUTH_TOKEN` to docker-compose env for all services. Make auth optional (skip if env var empty) for local dev. |
| P0-2: pprof isolation | Low -- only affects debug tooling. | Verify pprof still works on the new port. |
| P0-3: Reject grpcs:// | Low -- no existing subscriptions should use grpcs:// since it was never functional. | Grep existing test fixtures for grpcs:// references. |
| P1-1: Typed patch struct | Medium -- changes request deserialization path. | Existing handler_test.go covers PATCH. Run full test suite. |
| P1-2: DLQ mutex | Low -- additive change, no behavior change. | Race detector test. |
| P1-3: HTTP timeouts | Low -- might disconnect very slow legitimate clients. | Use generous timeouts (30s read, 60s write). |
| P1-4: Rate limiting | Medium -- could reject legitimate burst traffic if limit is too low. | Make limit configurable, default high (10k/s), only enforce on ingest. |

---

# Tighten the plan into 4-9 small tasks (STRICT)

### Task 1: Add Bearer Token Auth Middleware (P0-1)
- **Outcome:** All admin and ingest endpoints require `Authorization: Bearer <token>` header when `API_AUTH_TOKEN` env var is set. Health and metrics endpoints are exempt. Inter-service polling passes the token.
- **Files to create/modify:** New `internal/middleware/auth.go`, modify `cmd/admin/main.go`, `cmd/ingest/main.go`, `cmd/delivery/main.go`, `internal/ingest/config_poller.go`, `internal/delivery/cache.go`, `internal/config/config.go`, `deployments/docker-compose.yml`
- **Verification:**
  ```bash
  go test ./internal/middleware/... -v
  go test ./internal/admin/... -v
  # Manual: curl without/with token
  ```
- **Commit message:** `feat(security): add bearer token auth middleware to admin and ingest APIs`

### Task 2: Isolate pprof to Separate Listener (P0-2)
- **Outcome:** pprof endpoints are served on `:6060` (not the main port). `PPROF_ENABLED` defaults to `"false"`. Docker-compose does not expose 6060.
- **Files to create/modify:** `cmd/admin/main.go`, `cmd/ingest/main.go`, `cmd/delivery/main.go`
- **Verification:**
  ```bash
  curl -sf http://localhost:8080/debug/pprof/ && echo "FAIL: pprof on main port" || echo "PASS"
  PPROF_ENABLED=true go run ./cmd/admin/... &
  curl -sf http://localhost:6060/debug/pprof/ && echo "PASS" || echo "FAIL"
  ```
- **Commit message:** `fix(security): move pprof to dedicated internal port, disable by default`

### Task 3: Reject grpcs:// and Fix parseTarget (P0-3)
- **Outcome:** Subscription creation/update with `grpcs://` target_endpoint returns 400. `parseTarget` only handles `grpc://`.
- **Files to create/modify:** `internal/admin/validation.go`, `internal/delivery/grpcclient.go`, `internal/admin/validation_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -run TestValidat -v
  go test ./internal/delivery/... -v
  ```
- **Commit message:** `fix(security): reject grpcs:// endpoints until TLS is implemented`

### Task 4: Replace PATCH map[string]any with Typed Struct (P1-1)
- **Outcome:** PATCH handler deserializes into `SubscriptionPatchRequest` struct with pointer fields. Malformed types return 400 instead of panicking.
- **Files to create/modify:** `internal/admin/validation.go`, `internal/admin/handler.go`, `internal/admin/store.go`, `internal/admin/handler_test.go`
- **Verification:**
  ```bash
  go test ./internal/admin/... -v -count=1
  # Confirm: PATCH with {"enabled":"yes"} returns 400
  ```
- **Commit message:** `fix(security): use typed struct for subscription PATCH to prevent panics`

### Task 5: Fix DLQ Writer Data Race (P1-2)
- **Outcome:** `DLQWriter.createdTopics` access is protected by `sync.Mutex`. Race detector passes.
- **Files to create/modify:** `internal/delivery/dlq.go`
- **Verification:**
  ```bash
  go test ./internal/delivery/... -race -v -count=1
  ```
- **Commit message:** `fix(security): add mutex to DLQWriter.createdTopics to prevent data race`

### Task 6: Add HTTP Server Timeouts (P1-3)
- **Outcome:** All three HTTP servers set `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, and `IdleTimeout`.
- **Files to create/modify:** `cmd/admin/main.go`, `cmd/ingest/main.go`, `cmd/delivery/main.go`
- **Verification:**
  ```bash
  go vet ./cmd/...
  # Manual: review server config
  ```
- **Commit message:** `fix(security): set HTTP server timeouts to prevent slowloris`

### Task 7: Add Ingest Rate Limiting Middleware (P1-4)
- **Outcome:** Ingest `POST /v1/events` is rate-limited by a configurable token bucket. Returns 429 when exceeded.
- **Files to create/modify:** New `internal/middleware/ratelimit.go`, `cmd/ingest/main.go`, `internal/config/config.go`
- **Verification:**
  ```bash
  go test ./internal/middleware/... -v
  # Load test: hey -n 1000 -c 50 ... and verify 429 responses
  ```
- **Commit message:** `feat(security): add token-bucket rate limiter to ingest endpoint`

---

### Top 3 Risks/Unknowns

**Risk 1: Auth middleware breaks inter-service polling.**
- The ingest and delivery services poll the admin API. Adding auth means these services must also send the token. If the token env var is missing or mismatched, services will fail to poll config and become stale.
- Validation: Deploy to docker-compose with the token set in all services. Verify `config_version` polling works end-to-end. Time: ~10 minutes.

**Risk 2: Rate limiting rejects legitimate burst traffic.**
- If the default rate limit is too conservative, normal publish bursts could be rejected.
- Validation: Run the existing load test with a 10k/s limit. Verify baseline throughput is not impacted. Adjust default upward if needed. Time: ~10 minutes.

**Risk 3: Typed PATCH struct changes API behavior for edge-case inputs.**
- Clients sending numeric values where booleans are expected (e.g., `"enabled": 1`) currently work via `toInt`/`toFloat` coercion. A typed struct will reject these.
- Validation: Review handler_test.go for edge cases. Add test for `"enabled": 1` to confirm it returns 400 with clear message. Time: ~5 minutes.

---

# CLAUDE.md contributions (do NOT write the file; propose content)

## From Security Reviewer

### Coding Style
- Never use `v.(Type)` without the comma-ok pattern in handler code. Always: `val, ok := v.(Type); if !ok { ... }`.
- All SQL must use parameterized queries. No `fmt.Sprintf` in SQL strings.
- All HTTP handlers should be behind auth middleware once `API_AUTH_TOKEN` is configured.
- pprof must never be registered on user-facing HTTP mux.

### Dev Commands
```bash
go test ./... -race -count=1           # race detector catches data races
go vet ./...                           # static analysis
```

### Before You Commit Checklist
- [ ] No new endpoints added without auth middleware coverage
- [ ] No `v.(Type)` assertions without comma-ok in handler/store code
- [ ] `go test -race` passes
- [ ] No secrets (tokens, passwords) in committed code or docker-compose
- [ ] pprof not registered on main serving mux

### Guardrails
- `grpcs://` is not supported. Do not add code that accepts it without implementing real TLS.
- Never log event payloads, auth tokens, or gRPC target credentials.
- Default `PPROF_ENABLED` must be `false`.
- Rate limiting env vars must have sane defaults (not zero/unlimited).

---

# EXPLAIN.md contributions (do NOT write the file; propose outline bullets)

## From Security Reviewer

### Security Posture
- MVP has no authentication. All endpoints are open. This is explicitly accepted for local-only development.
- Inter-service communication (HTTP, Kafka, gRPC delivery) is all plaintext. TLS is deferred to production deployment.
- SQLite queries use parameterized statements throughout -- no SQL injection risk.
- Input validation is enforced at API boundaries (admin + ingest).

### Key Security Decisions + Tradeoffs
- No auth for MVP: simplifies local development. Tradeoff: cannot deploy to any shared network.
- Plaintext Kafka: simplifies docker-compose setup. Tradeoff: no encryption of events in transit.
- `grpcs://` silently falls back to insecure: a known bug to be fixed (reject until TLS is implemented).

### Known Gaps (to address before production)
- Authentication and authorization on all API endpoints.
- TLS on all transport layers (HTTP, Kafka, gRPC).
- Rate limiting on ingest.
- Audit logging for admin operations.
- HTTP server timeouts for DoS protection.

---

## READY FOR APPROVAL
