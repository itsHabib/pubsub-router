Phase: Reviewer Team Kickoff (Code Review + Simplification Suggestions)

We are running a Reviewer team with 6 teammates. Each teammate will review one part of the codebase and produce a suggestion document focused on improvements and simplifications.

Team members (fixed roles + outputs):
1) Frontend Reviewer → writes ONLY /docs/review/FRONTEND_REVIEW.md
2) Backend Reviewer — Admin API → writes ONLY /docs/review/ADMIN_API_REVIEW.md
3) Backend Reviewer — Ingest → writes ONLY /docs/review/INGEST_REVIEW.md
4) Backend Reviewer — Delivery → writes ONLY /docs/review/DELIVERY_REVIEW.md
5) Security Reviewer → writes ONLY /docs/review/SECURITY_REVIEW.md
6) Infra / Platform Reviewer → writes ONLY /docs/review/INFRA_PLATFORM_REVIEW.md

Goal of this phase:
- Review the current implementation/code and docs
- Identify complexity, risks, and maintainability issues
- Propose concrete ways to improve and/or simplify
- Prioritize recommendations (must-fix vs should-fix vs nice-to-have)
- Avoid unnecessary redesign unless the current design is clearly harmful

Rules:
- Everyone starts in PLAN MODE.
- Everyone must follow /docs/TEMPLATE.md exactly for the planning structure.
- Each teammate writes ONLY their assigned review doc under /docs/review/.
- No code changes during the review planning/output phase.
- Recommendations should be specific and actionable (not vague opinions).
- Prefer simplification and clarity over adding new abstractions.
- Keep the “Tighten the plan into … small tasks” section strictly to **4–9 tasks**.
- End each doc with READY FOR APPROVAL.

Review expectations for every teammate:
- Read the relevant code and supporting docs first (and note what was reviewed).
- Produce a review document that includes:
  1) What is working well (briefly)
  2) Top issues / risks / complexity hotspots
  3) Simplification opportunities (remove code, merge abstractions, reduce indirection, clarify interfaces)
  4) Suggested changes, prioritized:
     - P0 (must fix)
     - P1 (should fix)
     - P2 (nice to have)
  5) Verification plan for each major suggestion (how we prove it helped)
  6) Risk of making the change (migration/compatibility/test impact)
- If proposing a refactor, include a safer incremental path.
- If suggesting performance/security improvements, include how to measure/validate impact.

Inputs (treat as truth if present):
- /docs/arch/ARCH.md
- /docs/arch/API_CONTRACT.md
- /docs/backend/*.md
- /docs/ui/*.md
- /docs/ops/*.md
- /docs/perf/*.md
- Source code, tests, docker-compose files, CI config, deployment/config manifests

Role-specific review scope:
- Frontend Reviewer:
  - UI structure, state/data fetching, API integration patterns, component complexity, UX consistency, error/loading states, build/dev workflow
- Backend Reviewer — Admin API:
  - endpoint design, validation, error handling, persistence/config model, API consistency, testability, code organization
- Backend Reviewer — Ingest:
  - envelope validation, routing logic, Kafka producer usage, backpressure/failure behavior, observability, performance hotspots
- Backend Reviewer — Delivery:
  - subscription discovery/reload, consumer/group strategy, gRPC push delivery logic, retries/backoff/DLQ, concurrency/backpressure, idempotency guidance
- Security Reviewer:
  - input validation, auth/authz gaps, secrets handling, transport security assumptions, unsafe defaults, tenant isolation risks, abuse vectors, auditability
- Infra / Platform Reviewer:
  - docker-compose topology, service dependencies/healthchecks, config management, operability, local dev UX, CI/CD hooks, observability provisioning, deployment readiness

Output quality bar:
- Suggest improvements that are realistic for the current project stage.
- Call out overengineering and ways to simplify.
- Do not propose “rewrite everything.”
- Be explicit about what to defer.

After all 6 review docs are complete:
- Team lead must verify that **all teammates have finished** and that each assigned review doc exists and ends with **READY FOR APPROVAL** before proceeding.
- Wait for approval before any implementation/refactor work begins.
- Then we can spin up a Fix/Refactor team to execute approved suggestions incrementally.

