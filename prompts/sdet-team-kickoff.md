Phase: SDET Team Kickoff (E2E)

We are running an SDET team with 2 teammates only:
1) SDET Lead → writes ONLY /docs/test/E2E_PLAN.md
2) Test Infra → writes ONLY /docs/test/INFRA_PLAN.md

Context:
- We already have an Admin API and an Ingest layer (Go).
- System goal: Kafka-backed Pub/Sub router with subscriptions that deliver to a target gRPC endpoint (push delivery), with retries + DLQ.
- We want end-to-end tests that validate user flows and failure behavior, and (where possible) assert Prometheus metrics.

Rules:
- Everyone stays in PLAN MODE. No code changes.
- Everyone must follow /docs/TEMPLATE.md exactly.
- Each teammate writes ONLY their assigned doc under /docs/test/.
- Keep the “Tighten the plan into … small tasks” section strictly to **5–12 tasks**.
- End with READY FOR APPROVAL.

Now spawn both teammates using the two spawn prompts I provide next. Wait for both docs to be completed before doing any synthesis.

