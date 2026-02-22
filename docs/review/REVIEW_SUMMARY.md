# Review Summary — pubsub-router

> Cross-cutting themes and top findings from all 6 reviews.
> Full details in each reviewer's doc under `/docs/review/`.

---

## Overall Health

The codebase is well-structured, readable, and has good fundamentals: clean service decomposition, solid test harness, proper Prometheus instrumentation, a working multi-stage build, and sensible Kafka consumer semantics. The main risks are concentrated in a few specific correctness bugs and a systemic gap in authentication/authorization.

---

## Cross-Cutting Themes

### 1. No Authentication Anywhere (P0 — Security + Admin API + Ingest)
Zero auth on every HTTP and gRPC endpoint. Admin API, Ingest API, and Delivery gRPC server are all open. This is the most impactful single gap and appears in three separate reviews.

### 2. Data Races / Concurrency Bugs (P0 — Delivery + Security)
The DLQ writer's `createdTopics` map is accessed concurrently without a mutex. Found independently by both the Delivery and Security reviewers. Will cause intermittent crashes under load.

### 3. Silent Security Downgrades (P0 — Delivery + Security)
The `grpcs://` scheme is accepted by the delivery worker but silently falls back to plaintext if TLS setup fails. A misconfigured subscriber gets unencrypted delivery with no warning or error.

### 4. Config Mutations Are Not Transactional (P0 — Admin API)
Config version increment is not atomic with the store write. A crash between the two leaves stale version state. Delete topic does Kafka-first then store-second with no rollback — opposite of the safer create path.

### 5. Kafka Session Timeout Not Configured (P0 — Delivery)
Retry backoff can exceed the default 10 s Kafka session timeout, triggering rebalance loops. Requires one config value to fix.

### 6. Prometheus Label Cardinality Bomb (P0 — Ingest)
User-supplied topic names flow directly into Prometheus metric labels without sanitization. A high-cardinality topic namespace will exhaust Prometheus memory.

### 7. pprof Exposed on Main Port (P0 — Security)
Go's pprof profiler is enabled by default and served on the same port as the Admin API. Exposes heap dumps, goroutine traces, and CPU profiles to anyone with network access.

### 8. Validation Inconsistency (P1 — Frontend + Ingest + Admin API)
- Frontend: Zod schemas exist but forms use inline validators — schemas are never wired in, creating drift risk.
- Ingest: Validation logic is duplicated between `core` and `ingest` packages.
- Admin API: `partitions=0` is silently accepted instead of rejected; `UpdateSubscription` uses bare type assertions that can panic.

### 9. Missing Tests for Critical Paths (P1 — Delivery + Admin API)
`consumer.go` and `dispatcher.go` (the two hottest files in delivery) have no unit tests. Admin API has no validation boundary tests or Kafka admin mock tests.

### 10. Observability Gaps (P1 — Admin API + Ingest + Infra)
Admin API has no per-endpoint request metrics despite it being planned. Ingest has no topic cache staleness metrics. Kafka ports are not exposed to the host, blocking local debugging with `kcat`/`kafka-console-consumer`.

---

## P0 Summary (must fix before next milestone)

| # | Issue | Reviewer(s) |
|---|-------|-------------|
| 1 | No auth on any endpoint | Security, Admin API |
| 2 | DLQ `createdTopics` data race | Delivery, Security |
| 3 | `grpcs://` silent plaintext fallback | Delivery, Security |
| 4 | Non-transactional config version + delete rollback | Admin API |
| 5 | Kafka session timeout vs. retry backoff mismatch | Delivery |
| 6 | Unsanitized topic names as Prometheus labels | Ingest |
| 7 | pprof exposed on main port | Security |

---

## Suggested Fix Order

1. **Data race** (DLQ map mutex) — small, low risk, prevents crashes
2. **pprof** — one-line disable or port change
3. **Kafka session timeout** — one config value
4. **Prometheus label sanitization** — small utility function
5. **Config version atomicity + delete ordering** — medium risk, needs care
6. **gRPCS silent downgrade** — fail-fast on TLS error instead of fallback
7. **Auth** — largest scope; agree on strategy (API key vs. mTLS vs. OIDC) before implementing

---

*All 6 review docs end with READY FOR APPROVAL.*
*Detailed tasks, verification plans, and risk assessments are in each reviewer's doc.*
