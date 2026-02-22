# /docs/review/INFRA_PLATFORM_REVIEW.md -- Infrastructure & Platform Review

> Following `/docs/TEMPLATE.md` verbatim.
> - Start in **PLAN MODE**.
> - **No code**.
> - Keep the "Tighten the plan..." section to **4-9 tasks**.
> - End with **READY FOR APPROVAL**.

---

## You are in PLAN MODE.

### Project
I want to do a **Kafka-backed Pub/Sub Router with Admin UI**.

**Goal:** review the **infrastructure and platform layer** in which we **run, observe, and operate the pubsub-router system locally via docker-compose, with Prometheus/Grafana observability and a multi-stage Dockerfile build**.

### Role + Scope
- **Role:** Infra/Platform Reviewer
- **Scope:** docker-compose topology and service wiring, service dependencies and healthchecks, config management (env vars, volumes, secrets), operability (startup order, graceful shutdown), local dev UX, CI/CD hooks and Makefile targets, observability provisioning (Prometheus, Grafana), deployment readiness (Dockerfile multi-stage build). I do NOT own application business logic, API design, or frontend implementation.
- **File you will write:** `/docs/review/INFRA_PLATFORM_REVIEW.md`
- **No-touch zones:** do not edit any other files; do not write code.

---

## What Is Working Well

1. **Clean docker-compose profile separation.** The `e2e`, `observability`, `loadtest`, and `e2e-run` profiles are well-segmented. Developers can bring up only what they need: `--profile e2e` for integration testing, add `--profile observability` for dashboards, or `--profile loadtest` for perf runs. This avoids "always running everything" overhead.

2. **Healthchecks on every service.** Kafka, admin, ingest, delivery, and fake-receiver all have healthcheck definitions with reasonable intervals and retry counts. The `depends_on: service_healthy` conditions enforce correct startup ordering (Kafka first, then admin, then ingest/delivery, then test-runner/loadtest).

3. **Multi-stage Dockerfile is well-structured.** The Dockerfile builds the UI (Node), compiles all Go binaries (single builder stage), and produces four minimal Alpine runtime images (admin, ingest, delivery, test-runner). This keeps final images small and avoids shipping build tools.

4. **Prometheus scrape config is complete.** All four user services (admin, ingest, delivery, fake-receiver) are listed as scrape targets. The 5-second scrape interval is appropriate for local perf testing.

5. **Grafana provisioning is properly set up.** Datasource and dashboard provisioning are configured via volume mounts with `:ro` for security. Three dashboard JSON files are pre-provisioned (overview, perf-overview, perf-deepdive). Anonymous access is enabled for local dev convenience.

6. **Makefile provides essential shortcuts.** `make up`, `make down`, `make build`, `make test`, `make lint` cover the common workflows. Loadtest targets (`loadtest-smoke`, `loadtest-steady`, `loadtest-soak`, `loadtest-all`) are well-organized.

7. **Kafka KRaft mode (no ZooKeeper).** Using `apache/kafka:3.7.0` in KRaft mode eliminates the ZooKeeper dependency, reducing container count and startup complexity. Auto-topic-creation is disabled (`KAFKA_AUTO_CREATE_TOPICS_ENABLE=false`), which forces explicit topic management through the admin service -- good for correctness.

8. **E2E test runner is containerized.** The `test-runner` target in the Dockerfile compiles E2E tests into a binary, and the docker-compose `test-runner` service runs it inside the network. This means tests use the same DNS as other services, avoiding host-vs-container networking issues.

---

## Top Issues / Risks / Complexity Hotspots

### Issue 1: Kafka ports are not exposed to the host (P0)

The Kafka service has no `ports:` mapping. While services within the docker-compose network can reach `kafka:9092`, developers cannot connect from the host for debugging (e.g., `kcat`, `kafka-console-consumer`, Kafka UI tools). This also means the `KAFKA_ADVERTISED_LISTENERS` only advertises `kafka:9092`, which is unreachable from outside the compose network.

**Impact:** Debugging Kafka issues during development requires exec-ing into containers. Cannot use local tooling to inspect topics/offsets.

### Issue 2: No volumes or port exposure on ingest/delivery services (P1)

Ingest and delivery services have no host port mappings. While they are reachable within the compose network, developers cannot `curl` them from the host for ad-hoc testing. The admin service correctly exposes `8080:8080`, but ingest (8081) and delivery (8082) are unexposed.

**Impact:** Developers must use another container or `docker exec` to interact with ingest/delivery endpoints. Load testing from the host is impossible without port mappings.

### Issue 3: Fake-receiver ports not exposed to host (P1)

Similar to Issue 2, the `fake-receiver` service has no `ports:` mapping. The E2E test runner runs inside the compose network so it works, but developers cannot inspect the fake receiver from the host (`curl http://localhost:50052/events`).

**Impact:** Manual debugging of E2E test results requires exec-ing into containers.

### Issue 4: No `make e2e` target (P1)

The Makefile has `make up` and `make down` but no target that runs the E2E test suite. The `e2e-run` profile exists in docker-compose but is not wired into the Makefile. Developers must know to run `docker compose ... --profile e2e --profile e2e-run up --build` manually.

**Impact:** Higher friction for running E2E tests. New contributors may not discover the `e2e-run` profile.

### Issue 5: `make up` activates all profiles simultaneously (P1)

The `COMPOSE` variable in the Makefile includes `--profile e2e --profile observability --profile loadtest`, and `make up` uses `--profile e2e --profile observability`. This means `make up` always starts the full E2E stack plus observability -- there is no way to start just the core services for lightweight development.

**Impact:** Heavier resource usage on developer machines. No lightweight "just admin + kafka" mode.

### Issue 6: No graceful shutdown configuration (P2)

None of the services define `stop_grace_period` in docker-compose. The default is 10 seconds, which may be insufficient for Kafka consumer group rebalancing (delivery service) or for draining in-flight gRPC calls. There is no evidence of signal handling (SIGTERM) in the service binaries (out of scope for this review to verify, but the infra should configure it).

**Impact:** Risk of unclean shutdown during `make down`, potentially causing consumer group rebalance delays on next startup.

### Issue 7: Admin SQLite volume but no backup/reset mechanism (P2)

The `admin-data` volume persists the SQLite database across restarts, which is correct for dev continuity. However, there is no `make reset` or similar target to wipe state and start fresh. The `make down` does not use `-v` to remove volumes.

**Impact:** Stale state from previous test runs can cause confusing failures. Developers must manually `docker compose down -v`.

### Issue 8: Loadtest service depends on all profiles but `make up` does not start loadtest profile (P2)

The `loadtest` service is under the `loadtest` profile, but `make up` only starts `e2e` and `observability` profiles. The `COMPOSE` variable in Makefile includes `--profile loadtest`, but it is only used in the `LOADTEST` variable for `docker compose run`. The loadtest targets (`loadtest-smoke` etc.) use `$(LOADTEST)` which includes `--no-deps`, so the loadtest container runs without starting its dependencies -- it assumes the stack is already running via `make up`.

This works but is fragile: the loadtest depends on services being healthy, and `--no-deps` skips the healthcheck wait.

**Impact:** Loadtest could fail silently if the stack is not fully healthy.

### Issue 9: Dockerfile copies entire source tree into builder (P2)

The builder stage does `COPY . .` which includes `ui/`, `tests/`, `docs/`, `.git/`, etc. While the Go build only compiles `cmd/` and `internal/`, the large COPY increases build context size and cache invalidation. A `.dockerignore` file would help but was not checked (out of scope, but worth noting).

---

## Simplification Opportunities

1. **Consolidate profile usage in Makefile.** Instead of hardcoding multiple profile combinations, introduce separate targets: `make up-core` (just kafka + admin), `make up-e2e` (e2e profile), `make up-full` (e2e + observability). Keep `make up` as alias for `up-e2e`.

2. **Add port mappings for all services.** Expose ingest (8081), delivery (8082), and fake-receiver (50051, 50052) to the host. This eliminates the need for exec-based debugging and enables host-based tooling.

3. **Add `make e2e` target.** Wire `docker compose --profile e2e --profile e2e-run up --build --abort-on-container-exit` into the Makefile. This is the most common developer action and should be a one-command operation.

4. **Add `make reset` target.** `docker compose down -v` to wipe all volumes. Simple and prevents stale state confusion.

5. **Remove the `--no-deps` from loadtest COMPOSE variable.** Or document clearly that `make up` must be running before `make loadtest-*`. Better: add a dependency check in the loadtest targets.

---

## Suggested Changes (Prioritized)

### P0 -- Must Fix Before Production/Demo

| # | Change | Rationale |
|---|--------|-----------|
| P0-1 | Add `ports:` to Kafka service (`9092:9092`) | Enable host-based Kafka tooling and debugging. Add `PLAINTEXT_HOST` listener for host access. |

### P1 -- Should Fix Soon

| # | Change | Rationale |
|---|--------|-----------|
| P1-1 | Add `ports:` mappings for ingest (`8081:8081`), delivery (`8082:8082`), fake-receiver (`50051:50051`, `50052:50052`) | Enable host-based curl/debugging for all services |
| P1-2 | Add `make e2e` target that runs `docker compose --profile e2e --profile e2e-run up --build --abort-on-container-exit` | One-command E2E test execution |
| P1-3 | Add `make reset` target (`docker compose -f deployments/docker-compose.yml --profile e2e --profile observability down -v`) | Easy state cleanup between test runs |
| P1-4 | Split Makefile `up` into `up-core`, `up-e2e`, `up-full` | Lighter dev experience; not everyone needs observability |

### P2 -- Nice to Have

| # | Change | Rationale |
|---|--------|-----------|
| P2-1 | Add `stop_grace_period: 30s` to delivery service | Allow Kafka consumer group to rebalance cleanly |
| P2-2 | Add `stop_grace_period: 10s` to admin and ingest services | Explicit graceful shutdown period |
| P2-3 | Add a `.dockerignore` file excluding `docs/`, `.git/`, `tests/loadtest/`, `node_modules/` | Reduce Docker build context size and improve cache hits |
| P2-4 | Document the loadtest workflow (stack must be running) in Makefile comments or README | Prevent silent loadtest failures |

---

## Verification Plan for Each Major Suggestion

### P0-1: Kafka host port exposure
- **Verify:** After adding ports and `PLAINTEXT_HOST` listener, run `make up`. From host: `kcat -b localhost:9092 -L` should list broker metadata. If `kcat` is not available, `docker compose exec kafka kafka-topics.sh --bootstrap-server localhost:9092 --list` should work (already works, but host-based access is the new capability).
- **Risk:** Adding a second listener (`PLAINTEXT_HOST`) requires updating `KAFKA_LISTENERS`, `KAFKA_ADVERTISED_LISTENERS`, and `KAFKA_LISTENER_SECURITY_PROTOCOL_MAP`. If misconfigured, inter-service communication breaks. Test by publishing an event via ingest and verifying delivery.

### P1-1: Port mappings for all services
- **Verify:** `make up`, then `curl http://localhost:8081/healthz`, `curl http://localhost:8082/healthz`, `curl http://localhost:50052/healthz` all return 200.
- **Risk:** Port conflicts on developer machines. Mitigate by documenting required ports in README.

### P1-2: `make e2e` target
- **Verify:** `make e2e` should start the stack, run tests, and exit with 0 on success. Check exit code: `make e2e; echo $?`.
- **Risk:** Low. This is a new Makefile target only.

### P1-3: `make reset` target
- **Verify:** `make up`, create a topic via admin API, `make reset`, `make up` again, verify topic list is empty.
- **Risk:** Low. Just a `down -v` wrapper.

### P1-4: Split Makefile `up` targets
- **Verify:** `make up-core` starts only kafka + admin. `make up-e2e` adds ingest, delivery, fake-receiver. `make up-full` adds prometheus, grafana.
- **Risk:** Breaking existing developer workflows if `make up` behavior changes. Mitigate by keeping `make up` as alias for `up-e2e` (current behavior minus observability).

### P2-1/P2-2: Graceful shutdown
- **Verify:** `make up`, start a load test, run `make down`, check delivery service logs for "shutting down" message (if implemented). Verify next `make up` does not show rebalance delays > 5s.
- **Risk:** Low. `stop_grace_period` only affects the SIGTERM-to-SIGKILL window.

### P2-3: `.dockerignore`
- **Verify:** `docker compose build 2>&1 | grep "sending build context"` -- context size should decrease. Compare build times before/after.
- **Risk:** Accidentally excluding required files. Test by running full `make build` and `make e2e` after adding `.dockerignore`.

---

## Risk of Making Each Change

| Change | Risk Level | Notes |
|--------|-----------|-------|
| P0-1 Kafka ports | **Medium** | Kafka listener config is finicky. Wrong advertised listener breaks inter-service communication. Test thoroughly. |
| P1-1 Service ports | **Low** | Adding ports does not affect internal networking. Only risk is host port conflicts. |
| P1-2 `make e2e` | **Low** | New target only, no existing behavior changed. |
| P1-3 `make reset` | **Low** | Destructive by design, but clearly named. |
| P1-4 Split `up` | **Low-Medium** | If `make up` changes behavior, existing muscle memory breaks. Keep `make up` working. |
| P2-1/2 Grace period | **Low** | Only adds config, does not change code. |
| P2-3 `.dockerignore` | **Low-Medium** | Could accidentally exclude needed files. Needs testing. |
| P2-4 Docs | **None** | Documentation only. |

---

# Tighten the plan into 4-9 small tasks

### Task 1: Add port mappings for all services in docker-compose

- **Outcome:** All services have host port mappings: Kafka `9092:9092` (with host listener), ingest `8081:8081`, delivery `8082:8082`, fake-receiver `50051:50051` and `50052:50052`. Developers can reach all services from the host.
- **Files to create/modify:** `deployments/docker-compose.yml`
- **Exact verification command(s):**
  ```bash
  make up
  curl -sf http://localhost:8080/healthz  # admin (already exposed)
  curl -sf http://localhost:8081/healthz  # ingest (newly exposed)
  curl -sf http://localhost:8082/healthz  # delivery (newly exposed)
  curl -sf http://localhost:50052/healthz # fake-receiver (newly exposed)
  ```
- **Suggested commit message:** `fix(infra): expose all service ports to host for local dev access`

### Task 2: Add `make e2e` and `make reset` targets

- **Outcome:** `make e2e` runs the full E2E test suite in docker-compose (build, start, run tests, report result). `make reset` tears down all containers and volumes. Both are documented in the Makefile.
- **Files to create/modify:** `Makefile`
- **Exact verification command(s):**
  ```bash
  make e2e         # should exit 0 if tests pass
  make reset       # should remove all containers + volumes
  docker volume ls # should show no pubsub-related volumes
  ```
- **Suggested commit message:** `feat(infra): add make e2e and make reset targets`

### Task 3: Split Makefile `up` into tiered targets

- **Outcome:** Three `up` targets: `up-core` (kafka + admin only, no profile), `up-e2e` (e2e profile), `up-full` (e2e + observability). `make up` remains an alias for `up-e2e` to preserve existing behavior.
- **Files to create/modify:** `Makefile`
- **Exact verification command(s):**
  ```bash
  make up-core     # only kafka + admin start
  make down
  make up-e2e      # kafka + admin + ingest + delivery + fake-receiver
  make down
  make up-full     # everything including prometheus + grafana
  make down
  ```
- **Suggested commit message:** `feat(infra): tiered make up targets for lighter local dev`

### Task 4: Add graceful shutdown config to docker-compose

- **Outcome:** Delivery service has `stop_grace_period: 30s`. Admin and ingest have `stop_grace_period: 10s`. Kafka has `stop_grace_period: 30s`.
- **Files to create/modify:** `deployments/docker-compose.yml`
- **Exact verification command(s):**
  ```bash
  docker compose -f deployments/docker-compose.yml config | grep -A2 stop_grace_period
  # Should show configured values for admin, ingest, delivery, kafka
  make up
  make down  # observe clean shutdown in logs (no SIGKILL)
  ```
- **Suggested commit message:** `fix(infra): add stop_grace_period for clean service shutdown`

### Task 5: Add `.dockerignore` file

- **Outcome:** A `.dockerignore` at the project root excludes `docs/`, `.git/`, `node_modules/`, `*.md` (except Dockerfile-relevant ones), `.env*`, and test artifacts. Docker build context is smaller and cache invalidation is reduced.
- **Files to create/modify:** `.dockerignore` (new file)
- **Exact verification command(s):**
  ```bash
  docker compose -f deployments/docker-compose.yml build 2>&1 | head -5
  # Context size should be smaller
  make e2e  # verify tests still pass with the ignore rules
  ```
- **Suggested commit message:** `chore(infra): add .dockerignore to reduce build context`

### Task 6: Document loadtest workflow and port requirements

- **Outcome:** Makefile loadtest targets have comments explaining that `make up` (or `make up-full`) must be running first. README (or a `docs/ops/LOCAL_DEV.md`) lists all port requirements and the tiered `up` workflow.
- **Files to create/modify:** `Makefile` (comments), `README.md` or `docs/ops/LOCAL_DEV.md` (new)
- **Exact verification command(s):**
  ```bash
  grep -A3 'loadtest-smoke' Makefile  # should include prerequisite comment
  cat docs/ops/LOCAL_DEV.md           # should list ports and workflows
  ```
- **Suggested commit message:** `docs(infra): document loadtest workflow and port requirements`

---

### Top 3 Risks/Unknowns

**Risk 1: Kafka dual-listener configuration for host + container access.**
- Adding a `PLAINTEXT_HOST` listener on a separate port (e.g., 29092 mapped to host 9092) is the standard pattern but requires updating three Kafka env vars. Misconfiguration breaks inter-service messaging.
- Validation: After change, run `make e2e` end-to-end. If tests pass, inter-service Kafka is working. Then from host, run `kcat -b localhost:9092 -L` to verify host access. Time: ~10 minutes.

**Risk 2: Port conflicts on developer machines.**
- Ports 8080-8082, 9090, 3000, 50051-50052 must all be free. Developers running other services may have conflicts.
- Validation: Document all ports in README. Consider adding a `make check-ports` that verifies availability before `up`. Time: ~5 minutes.

**Risk 3: `make up` behavior change breaking existing workflows.**
- If anyone has muscle memory around `make up` always starting observability, changing it could surprise them.
- Validation: Keep `make up` as alias for `up-e2e` (which matches current non-observability behavior from the compose file). Add `make up-full` for the current full behavior. Announce in team chat. Time: ~5 minutes.

---

# CLAUDE.md contributions (do NOT write the file; propose content)

## From Infra/Platform Reviewer

### Coding Style
- Docker-compose services must always have a `healthcheck` definition.
- All services under a profile must be listed in the profile -- do not leave services outside all profiles (they would start on every `docker compose up`).
- Makefile targets should be documented with a comment above them.

### Dev Commands
```bash
make up-core      # Start kafka + admin only
make up-e2e       # Start full E2E stack (kafka, admin, ingest, delivery, fake-receiver)
make up-full      # Start everything including Prometheus + Grafana
make down         # Stop all containers
make reset        # Stop all containers AND remove volumes (fresh start)
make e2e          # Run E2E test suite (builds, starts stack, runs tests, reports)
make loadtest-smoke  # Run smoke load test (requires make up first)
make build        # Build Go binaries locally
make test         # Run unit tests
make lint         # Run go vet
```

### Before You Commit Checklist
- [ ] `docker compose -f deployments/docker-compose.yml config` validates without errors
- [ ] If you changed docker-compose.yml, run `make e2e` to verify the full stack works
- [ ] If you added a new service, add a healthcheck and add it to the appropriate profile
- [ ] If you added a new port, document it in `docs/ops/LOCAL_DEV.md`
- [ ] If you changed the Makefile, verify `make up` and `make down` still work

### Guardrails
- Never remove healthchecks from services -- they are required for `depends_on: service_healthy`.
- Never use `network_mode: host` -- use the default bridge network for service discovery.
- Always use named volumes for persistent data (not bind mounts from host for data).
- Bind mounts for config files should always use `:ro` (read-only).
- Never commit `.env` files with secrets. Use `environment:` in docker-compose for local dev defaults.

---

# EXPLAIN.md contributions (do NOT write the file; propose outline bullets)

## From Infra/Platform Reviewer

### Flow / Architecture
- All services run in a single docker-compose network. Service discovery uses container names as DNS (e.g., `kafka:9092`, `admin:8080`).
- Four profiles segment the stack: `e2e` (core services), `observability` (Prometheus + Grafana), `loadtest` (load generator), `e2e-run` (test runner).
- Multi-stage Dockerfile builds UI (Node) and Go binaries in two stages, then produces four minimal Alpine runtime images.

### Key Engineering Decisions + Tradeoffs
- Kafka KRaft mode (no ZooKeeper): fewer containers, simpler config, but KRaft is newer and has less community troubleshooting content.
- Profile-based composition over separate compose files: simpler to maintain, but all services must be in one file.
- Containerized E2E test runner: tests run inside the compose network, avoiding host-vs-container DNS issues, but slower iteration (requires rebuild).
- SQLite persistence via named volume: simple, survives container restarts, but no built-in backup.

### Limits of MVP + Next Steps
- No CI/CD pipeline (GitHub Actions, etc.) -- all local.
- No Kubernetes manifests or Helm charts.
- No secret management (all env vars are plaintext in docker-compose).
- No log aggregation (no ELK/Loki stack).
- No multi-broker Kafka setup (single broker, replication factor 1).

### How to Run Locally + How to Validate
- `make up` starts the E2E stack. `make up-full` adds observability.
- `make e2e` runs the E2E test suite end-to-end.
- `make reset` wipes all state for a clean start.
- Grafana at `http://localhost:3000`, Prometheus at `http://localhost:9090`.
- Service health: `curl http://localhost:{8080,8081,8082}/healthz`.

---

## READY FOR APPROVAL
