# Frontend Review -- Admin UI

> Reviewer: Frontend Reviewer
> Scope: `pubsub-router/ui/src/` -- React/TypeScript SPA
> Date: 2026-02-22

---

## You are in PLAN MODE.

### Project
Kafka-backed Pub/Sub Router with Admin UI.

**Goal:** build an **Admin UI** that manages topics and subscriptions, monitors system health, and surfaces configuration state against the Admin HTTP API at `:8080`.

### Role + Scope
- **Role:** Frontend Reviewer
- **Scope:** UI structure, state/data fetching, API integration, component complexity, UX consistency, build/dev workflow, test coverage. I own the review of `ui/src/`. I do NOT own backend Go code, infra, or deployment.
- **File written:** `/docs/review/FRONTEND_REVIEW.md`
- **No-touch zones:** no source code edits.

---

## What Is Working Well

1. **Clean API client layer.** `src/api/client.ts` provides a single `apiFetch` wrapper with typed error handling (`ApiError` class with status, code, message, details). All 11 API endpoints are covered with individual typed functions. No `fetch` calls leak into components.

2. **TanStack Query used correctly.** Server state is managed exclusively via `useQuery`/`useMutation`. Cache keys are consistent (`['topics']`, `['subscriptions', { topicId }]`, etc.). Mutations invalidate the correct cache keys. Polling is configured sensibly (10s for health, stale time 30s for CRUD pages).

3. **Zod schemas mirror backend validation rules.** Topic name regex, subscription field ranges, cross-field validation (`retry_max_backoff_ms >= retry_initial_backoff_ms`) are all defined once in `src/schemas/` with thorough unit tests (topic.test.ts: 13 tests, subscription.test.ts: 26 tests).

4. **Comprehensive error state handling per the plan.** Every page handles loading, error, empty, and 404 states. The 409 conflict on topic delete is surfaced with an inline alert linking to the subscriptions page. Forms map 400 field-level errors back to individual inputs via `setError`.

5. **Good component decomposition at the UI primitive level.** `Button`, `Badge`, `Spinner`, `ConfirmDialog`, `ErrorBanner`, `InlineAlert`, `EmptyState`, `NotFoundState`, `PageHeader`, `SkeletonRow` are all small, focused, and reusable.

6. **Solid test coverage for the API and schema layers.** `topics.test.ts` (4 tests covering all HTTP methods), `subscriptions.test.ts` (5 tests), plus the Zod schema tests. Component tests exist for `TopicCreatePage`, `DeleteTopicButton`, `FilterEditor`, `EnabledToggle`, and `SubscriptionDetailPage` edit form.

7. **Code-splitting via lazy routes.** All page components use `React.lazy()` with `Suspense` fallback, keeping the initial bundle small.

8. **Accessibility basics present.** `aria-label`, `aria-current`, `aria-modal`, `role="alert"`, `role="dialog"`, `aria-live="polite"` are used in the right places.

---

## Top Issues / Risks / Complexity Hotspots

### Issue 1 (P0): TopicCreatePage does not use Zod schemas for validation

`TopicCreatePage` defines inline validation via `react-hook-form`'s `register` options (pattern regex, manual `parseInt` + `isNaN` checks) instead of using the `createTopicSchema` Zod schema with a `zodResolver`. The Zod schema exists in `src/schemas/topic.ts` but is **never imported by any page component**. This means:
- Validation rules are duplicated (Zod schema vs. inline `register` validators).
- The Zod schemas can drift from what the forms actually enforce.
- The `@hookform/resolvers` package (for `zodResolver`) is not in `package.json`.

**Same issue applies to `SubscriptionCreatePage` and `SubscriptionDetailPage`** -- both use inline `register` validation instead of `createSubscriptionSchema` / `updateSubscriptionSchema`.

**Risk:** Validation drift between schemas and forms; the Zod schemas become dead code.

### Issue 2 (P0): ToastProvider is inside Layout, but the redirect route bypasses Layout

The root route `<Route path="/" element={<Navigate to="/topics" replace />} />` is **outside** the `<Route element={<Layout />}>` wrapper. This is fine for a redirect, but if any component rendered outside `Layout` calls `useToast()`, it will crash. More importantly, `Layout` is the only component that renders `ToastProvider`, so toasts are unavailable during the Suspense fallback before `Layout` mounts. This is low-risk today but fragile.

### Issue 3 (P1): SubscriptionDetailPage is a 436-line monolith

`SubscriptionDetailPage.tsx` contains:
- The `EditFormValues` interface and `toFormValues` helper
- The `buildPatch` function (30 lines of field-by-field comparison)
- The full page component with query, two mutations, form setup, `useEffect` for reset, and the entire render tree (read-only metadata, edit form with 10+ fields, delete dialog)

This is the most complex file in the codebase. It mixes data transformation, API orchestration, and presentation in one file.

### Issue 4 (P1): Duplicated table header markup across TopicsListPage

`TopicsListPage.tsx` renders the identical `<thead>` block twice -- once in the skeleton/loading state (line 67-80) and again in the data state (line 103-116). The column names `['Name', 'Partitions', 'Retention (hours)', 'Created At', 'Actions']` are duplicated in both blocks. If a column is added or renamed, both must be updated.

### Issue 5 (P1): GlobalHealthBadge uses query key `['health']` but HealthView uses `['healthz']`

`GlobalHealthBadge.tsx` line 32: `queryKey: ['health']`. `HealthView.tsx` line 13: `queryKey: ['healthz']`. Both call `getHealth()` (same endpoint). This means:
- Two independent cache entries for the same data.
- Double the polling requests to `/healthz` (one from the badge, one from the health page) when the health page is active.
- Invalidating one does not invalidate the other.

### Issue 6 (P1): ConfirmDialog does not trap focus or handle Escape key

The `ConfirmDialog` component renders a modal overlay with `role="dialog"` and `aria-modal="true"`, but:
- Focus is not moved into the dialog when it opens.
- Pressing Escape does not close the dialog.
- Focus is not trapped inside the dialog (tab can escape to elements behind the overlay).

This is an accessibility gap for keyboard users.

### Issue 7 (P2): FilterEditor syncs via `JSON.stringify(value)` in useEffect dependency

`FilterEditor.tsx` line 48: `useEffect` depends on `JSON.stringify(value)`. This works but:
- Runs `JSON.stringify` on every render to compute the dependency.
- The eslint-disable comment on line 47 suppresses the exhaustive-deps warning, hiding potential issues.
- If the parent re-renders with the same logical value but a new object reference, the effect fires unnecessarily and resets local row state (including any in-progress edits).

### Issue 8 (P2): No Playwright E2E tests exist

`package.json` lists `@playwright/test` as a devDependency and defines a `test:e2e` script, but there are no test files in a `tests/` directory or any `*.spec.ts` files. The E2E test infrastructure is scaffolded but empty.

### Issue 9 (P2): `HealthView` lastChecked timestamp is computed on every render

`HealthView.tsx` line 28: `const lastChecked = new Date().toLocaleTimeString()` runs on every render, not when data actually arrives. The displayed "Last checked" time does not reflect when the health check actually ran -- it reflects the last time React rendered the component.

---

## Simplification Opportunities

1. **Wire Zod schemas to forms via `zodResolver`.** Add `@hookform/resolvers` to `package.json`. Replace inline `register` validators in all three form pages with `resolver: zodResolver(schema)`. Remove the manual `parseInt`/validation logic in `TopicCreatePage`. This eliminates validation duplication and makes the Zod schemas the single source of truth.

2. **Extract the subscription edit form into its own component.** Move `EditFormValues`, `toFormValues`, `buildPatch`, and the form JSX from `SubscriptionDetailPage` into a `SubscriptionEditForm.tsx` component. The page component becomes a thin shell: fetch data, render read-only metadata, render `<SubscriptionEditForm>`, render delete button.

3. **Unify the health query key.** Change `GlobalHealthBadge` to use `queryKey: ['healthz']` (matching `HealthView`). This deduplicates the cache and eliminates double polling.

4. **Extract table header into a shared component or constant.** Define column definitions once per table (e.g., `const TOPIC_COLUMNS = ['Name', 'Partitions', ...]`) and render `<thead>` from it in both the skeleton and data states.

5. **Use `dataUpdatedAt` from TanStack Query for "Last checked" in HealthView.** Replace `new Date().toLocaleTimeString()` with `new Date(healthQuery.dataUpdatedAt).toLocaleTimeString()` to show the actual fetch time.

---

## Suggested Changes (Prioritized)

### P0 -- Must fix before merging

| # | Change | Files | Risk |
|---|--------|-------|------|
| P0-1 | Add `@hookform/resolvers` and wire `zodResolver` to all three form pages. Remove inline `register` validators. | `package.json`, `TopicCreatePage.tsx`, `SubscriptionCreatePage.tsx`, `SubscriptionDetailPage.tsx` | Low -- the Zod schemas already exist with tests; this is wiring, not new logic. |
| P0-2 | Unify health query key to `['healthz']` in `GlobalHealthBadge.tsx`. | `GlobalHealthBadge.tsx` | Trivial -- one-line change. |

### P1 -- Should fix soon

| # | Change | Files | Risk |
|---|--------|-------|------|
| P1-1 | Extract `SubscriptionEditForm` component from `SubscriptionDetailPage`. | New: `components/subscriptions/SubscriptionEditForm.tsx`. Modified: `SubscriptionDetailPage.tsx`. | Low -- pure refactor, existing tests cover the behavior. |
| P1-2 | De-duplicate table headers in `TopicsListPage` by extracting column definitions. Apply same pattern to `SubscriptionsListPage`. | `TopicsListPage.tsx`, `SubscriptionsListPage.tsx` | Trivial. |
| P1-3 | Add focus trap, Escape key handler, and auto-focus to `ConfirmDialog`. | `ConfirmDialog.tsx` | Low -- small accessibility improvement. No new dependencies needed (can use a `useEffect` with `addEventListener`). |

### P2 -- Nice to have

| # | Change | Files | Risk |
|---|--------|-------|------|
| P2-1 | Fix `HealthView` "Last checked" to use `dataUpdatedAt` from TanStack Query. | `HealthView.tsx` | Trivial. |
| P2-2 | Refactor `FilterEditor` to avoid `JSON.stringify` in useEffect dep. Use a ref or stable callback pattern instead. | `FilterEditor.tsx` | Low -- small internal refactor. |
| P2-3 | Add at least one Playwright E2E test (topic create flow) to validate the scaffolded infrastructure works. | New: `tests/topics.spec.ts`, `playwright.config.ts` | Medium -- requires docker-compose stack running; may need CI integration work. |

---

## Verification Plan

| Change | Verification |
|--------|-------------|
| P0-1 (zodResolver) | `npm run test:run` -- all existing schema + component tests pass. Manually test topic create form with invalid input to confirm Zod errors render. `npm run typecheck` passes. |
| P0-2 (health query key) | `npm run test:run` passes. Open health page, verify only one set of `/healthz` polling in browser Network tab. |
| P1-1 (extract SubscriptionEditForm) | `npm run test:run` -- existing `SubscriptionEditForm.test.tsx` passes unchanged. Manual test: edit a subscription, save, verify toast and data update. |
| P1-2 (table header dedup) | `npm run test:run` passes. Visual inspection: tables render identically before and after. |
| P1-3 (ConfirmDialog a11y) | Manual test: open delete dialog via keyboard, press Escape (closes), Tab stays inside dialog. Add a unit test for Escape key behavior. |
| P2-1 (HealthView timestamp) | Manual test: last-checked time updates only when data refreshes, not on every render. |
| P2-2 (FilterEditor) | Existing `FilterEditor.test.tsx` passes. Manual test: add/remove filter rows, verify no unexpected resets. |
| P2-3 (Playwright E2E) | `docker compose up -d && npm run test:e2e` -- at least one test passes green. |

---

## Risk Assessment per Change

| Change | Risk of Making the Change | Risk of NOT Making the Change |
|--------|--------------------------|------------------------------|
| P0-1 | Low. Zod schemas are tested; wiring `zodResolver` is mechanical. | High. Validation rules will drift between Zod schemas and forms. Zod schemas become misleading dead code. |
| P0-2 | Trivial. One-line string change. | Medium. Double polling, wasted bandwidth, confusing cache behavior. |
| P1-1 | Low. Pure refactor with no behavior change. | Medium. `SubscriptionDetailPage` stays at 436 lines, hard to modify and review. |
| P1-2 | Trivial. Extract array constant. | Low. Column name changes require two edits instead of one. |
| P1-3 | Low. Standard modal accessibility pattern. | Medium. Keyboard users cannot interact with the dialog properly. |
| P2-1 | Trivial. | Low. Timestamp is slightly inaccurate. |
| P2-2 | Low. Internal refactor. | Low. `JSON.stringify` on every render is negligible performance cost. |
| P2-3 | Medium. Requires CI integration and docker-compose. | Medium. No automated validation that the UI works end-to-end. |

---

## Tighten the Plan into 4-9 Small Tasks

### Task 1: Wire zodResolver to all form pages
- **Outcome:** All three form pages (`TopicCreatePage`, `SubscriptionCreatePage`, `SubscriptionDetailPage`) use `zodResolver` with the existing Zod schemas. Inline `register` validators removed. `@hookform/resolvers` added to `package.json`.
- **Files to create/modify:** `package.json`, `TopicCreatePage.tsx`, `SubscriptionCreatePage.tsx`, `SubscriptionDetailPage.tsx`
- **Verification:** `npm run test:run` (all pass), `npm run typecheck`, manual form submission with invalid input
- **Suggested commit message:** `fix(ui): wire Zod schemas to forms via zodResolver, remove inline validators`

### Task 2: Unify health query key
- **Outcome:** `GlobalHealthBadge` uses `queryKey: ['healthz']` matching `HealthView`. Single cache entry, no double polling.
- **Files to modify:** `GlobalHealthBadge.tsx`
- **Verification:** `npm run test:run`, check browser Network tab shows single polling stream
- **Suggested commit message:** `fix(ui): unify health query key to ['healthz'] across components`

### Task 3: Extract SubscriptionEditForm component
- **Outcome:** New `SubscriptionEditForm.tsx` contains the form interface, `toFormValues`, `buildPatch`, and form JSX. `SubscriptionDetailPage` imports it. Page drops from ~436 to ~150 lines.
- **Files to create/modify:** New `components/subscriptions/SubscriptionEditForm.tsx`, modify `SubscriptionDetailPage.tsx`
- **Verification:** `npm run test:run` (existing tests pass), manual edit + save subscription
- **Suggested commit message:** `refactor(ui): extract SubscriptionEditForm from SubscriptionDetailPage`

### Task 4: De-duplicate table headers in list pages
- **Outcome:** Column definitions extracted to constants. Single `<thead>` rendering function used for both skeleton and data states.
- **Files to modify:** `TopicsListPage.tsx`, `SubscriptionsListPage.tsx`
- **Verification:** `npm run test:run`, visual inspection of list pages
- **Suggested commit message:** `refactor(ui): de-duplicate table header markup in list pages`

### Task 5: Add ConfirmDialog keyboard accessibility
- **Outcome:** `ConfirmDialog` traps focus, closes on Escape, auto-focuses the cancel button on open.
- **Files to modify:** `ConfirmDialog.tsx`
- **Verification:** Manual keyboard test (Tab, Escape), add unit test for Escape handler
- **Suggested commit message:** `fix(ui): add focus trap and Escape handler to ConfirmDialog`

### Task 6: Fix HealthView timestamp and minor cleanups
- **Outcome:** "Last checked" uses `dataUpdatedAt` from TanStack Query. `FilterEditor` useEffect dependency cleaned up.
- **Files to modify:** `HealthView.tsx`, `FilterEditor.tsx`
- **Verification:** `npm run test:run`, manual check that timestamp updates only on data refresh
- **Suggested commit message:** `fix(ui): use dataUpdatedAt for health timestamp, clean up FilterEditor effect`

### Task 7: Add initial Playwright E2E test
- **Outcome:** `playwright.config.ts` configured, one E2E test for topic create flow (`tests/topics.spec.ts`). Validates scaffolded E2E infra works.
- **Files to create/modify:** `playwright.config.ts`, `tests/topics.spec.ts`
- **Verification:** `docker compose up -d && npm run test:e2e` -- test passes
- **Suggested commit message:** `test(ui): add initial Playwright E2E test for topic create flow`

---

### Top 3 Risks / Unknowns

**Risk 1: `@hookform/resolvers` version compatibility with react-hook-form v7 and Zod v3.**
- Validation: `npm install @hookform/resolvers`, verify `zodResolver` compiles without errors, run existing tests. < 5 minutes.

**Risk 2: ConfirmDialog focus trap may conflict with toast overlay z-index.**
- Validation: Open a confirm dialog while a toast is visible, verify both render correctly and focus stays in the dialog. < 5 minutes.

**Risk 3: Playwright E2E test requires the full docker-compose stack, which may not be available in all CI environments.**
- Validation: Run `docker compose up -d` and `npm run test:e2e` locally. If it works, document the CI requirement. < 10 minutes.

---

## CLAUDE.md Contributions (proposed, do NOT write the file)

### From Frontend Reviewer
- Always use `zodResolver` with the matching Zod schema when creating or modifying forms. Never duplicate validation logic in `register` options.
- Health-related queries must use `['healthz']` as the query key. Do not create alternative keys for the same endpoint.
- Keep page components under 200 lines. Extract form logic into dedicated form components.
- Run `npm run test:run && npm run typecheck` before committing UI changes.

---

## EXPLAIN.md Contributions (proposed outline bullets)

### From Frontend Reviewer
- Zod schemas in `src/schemas/` are the single source of truth for form validation; they mirror backend validation rules and are wired to React Hook Form via `zodResolver`.
- TanStack Query cache keys follow a convention: entity name as the first element, optional filters or ID as the second. Mutations invalidate related keys to trigger background refetch.
- The `ConfirmDialog` component is used for all destructive actions (delete topic, delete subscription). It includes focus trapping and Escape key handling.
- The health badge in the nav bar and the health page share the same query key (`['healthz']`) to avoid duplicate polling.

---

## READY FOR APPROVAL
