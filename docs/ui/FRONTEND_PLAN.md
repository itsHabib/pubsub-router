# /docs/ui/FRONTEND_PLAN.md -- Admin UI Frontend Plan

> Following `/docs/TEMPLATE.md` verbatim.
> - Start in **PLAN MODE**.
> - **No code**.
> - Keep the "Tighten the plan..." section to **4-9 tasks**.
> - End with **READY FOR APPROVAL**.

---

## You are in PLAN MODE.

### Project
I want to do a **Kafka-backed Pub/Sub Router with Admin UI**.

**Goal:** build an **Admin UI** in which we **manage topics and subscriptions, monitor system health, and surface configuration state -- all against the Admin HTTP API running at :8080**.

### Role + Scope
- **Role:** Frontend Architect
- **Scope:** SPA design, framework selection, route/page map, component hierarchy, API integration mapping, state management strategy, local dev workflow, test strategy, and implementation task breakdown. I own the `ui/` directory (static assets embedded in the admin binary). I do NOT own the Admin API implementation, backend Go code, docker-compose infrastructure, Kafka, Prometheus, or Grafana dashboards.
- **File you will write:** `/docs/ui/FRONTEND_PLAN.md`
- **No-touch zones:** do not edit any other files; do not write code.

---

## Functional Requirements
- **FR1:** Topics list page -- display all topics with name, partition count, retention, and creation date; link to detail; allow create and delete.
- **FR2:** Topic detail / create page -- show full topic fields; form to create a new topic (name, optional partitions, optional retention_hours); delete button with guard for subscriptions-exist conflict (409).
- **FR3:** Subscriptions list page -- display all subscriptions with name, topic, enabled status, and target endpoint; filterable by topic; link to detail; allow create.
- **FR4:** Subscription detail / create / edit page -- show all subscription fields; form to create a subscription; PATCH form to update mutable fields (filter, target, retry policy, dlq_enabled, enabled toggle); delete button.
- **FR5:** Operational status / health view -- poll `/healthz` and display system health badge; poll `GET /v1/admin/config/version` to surface the current config version and last-updated timestamp.
- **Tests required:** unit tests for utility functions, component tests for forms and lists, integration tests against the Admin API.
- **Metrics required:** N/A for the UI itself; the UI surfaces metrics indirectly via the health view and links to Grafana at `:3000`.

## Non-Functional Requirements
- Language/runtime: TypeScript throughout; no plain JavaScript.
- Local dev: `npm run dev` (or equivalent) starts a dev server with a proxy to the admin service at `:8080`.
- Observability: the UI surfaces `/healthz` status and `GET /v1/admin/config/version` polling results.
- Safety: all destructive actions (delete topic, delete subscription) require an explicit confirmation step; 409 conflicts are shown as user-readable messages.
- Documentation: README + CLAUDE.md + EXPLAIN.md contributions.
- Performance: N/A for this admin-only SPA -- correctness and clarity matter more than throughput. The SPA is served as embedded static files from the admin binary.

---

## Assumptions / System Model
- **Deployment environment:** SPA is embedded in the admin binary via Go's `embed` directive and served at the `/` path. In local dev, a separate dev server proxies `/v1/admin/` calls to `http://localhost:8080`.
- **Failure modes:** network error (show error banner, retry button); 400 validation errors (show field-level messages); 404 (show not-found state); 409 conflict (show human-readable conflict message, e.g., "Topic has subscriptions -- delete them first"); 503 (show "Service unavailable" banner with retry).
- **Delivery guarantees:** not applicable to the UI.
- **Multi-tenancy:** none for MVP.
- **Frozen decisions from ARCH.md and ADMIN_API.md:** Admin service runs on `:8080`; API base path is `/v1/admin`; 9 CRUD endpoints for topics and subscriptions plus `GET /v1/admin/config/version` and `GET /healthz`; SQLite-backed; config version polling is the change-detection mechanism for other services (UI will also poll it to surface staleness).

---

## Data Model (as relevant to my role)

### Topic (displayed / created via the UI)
| Field | Type | Mutable | Notes |
|-------|------|---------|-------|
| id | string (UUID) | no | displayed in detail view, used in URL |
| name | string | no | displayed prominently; create-form input |
| partitions | int | no | default 6; optional create-form input |
| retention_hours | int | no | default 168; optional create-form input |
| created_at | string (RFC3339) | no | displayed as formatted date |

### Subscription (displayed / created / edited via the UI)
| Field | Type | Mutable | Notes |
|-------|------|---------|-------|
| id | string (UUID) | no | displayed in detail view, used in URL |
| name | string | no | displayed; create-form input |
| topic_id | string (UUID) | no | create-form select (populated from topic list) |
| filter | map[string]string | yes | key-value pair editor in edit form |
| target_endpoint | string | yes | text input; grpc:// or grpcs:// scheme |
| target_method | string | yes | text input |
| retry_max_attempts | int (1-20) | yes | number input with range |
| retry_initial_backoff_ms | int (100-60000) | yes | number input |
| retry_max_backoff_ms | int | yes | number input (>= initial) |
| retry_backoff_multiplier | float (1.0-10.0) | yes | number input |
| dlq_enabled | bool | yes | checkbox / toggle |
| enabled | bool | yes | primary toggle, prominent in list and detail |
| created_at | string (RFC3339) | no | displayed as formatted date |
| updated_at | string (RFC3339) | no | displayed as formatted date |

### Config Version (polled by health view)
| Field | Type | Notes |
|-------|------|-------|
| config_version | int64 | displayed as integer; updates on any mutation |
| updated_at | string (RFC3339) | formatted date of last config change |

### Validation Rules (enforced in UI forms before API call)
- Topic name: `^[a-z][a-z0-9-]{2,127}$` -- validated client-side with live feedback.
- Subscription name: same pattern.
- target_endpoint: must start with `grpc://` or `grpcs://`.
- retry_max_attempts: 1-20 (integer).
- retry_initial_backoff_ms: 100-60000.
- retry_max_backoff_ms: must be >= retry_initial_backoff_ms, max 300000.
- retry_backoff_multiplier: 1.0-10.0.
- Filter entries: max 10 entries; keys and values non-empty strings, max 64 chars each.
- Server-side validation errors (400 response with field-level `details`) are mapped to field-level UI error messages.

---

## APIs (as relevant to my role)

The UI consumes the following endpoints (all documented in ADMIN_API.md). Every call goes through the same fetch wrapper that handles loading state, error normalization, and toast notifications.

### Admin API surface consumed by the UI

| # | Method | Path | Used by |
|---|--------|------|---------|
| 1 | POST | `/v1/admin/topics` | Topic create form submission |
| 2 | GET | `/v1/admin/topics` | Topics list page initial load and refresh |
| 3 | GET | `/v1/admin/topics/{id}` | Topic detail page load |
| 4 | DELETE | `/v1/admin/topics/{id}` | Topic delete button (with confirmation) |
| 5 | POST | `/v1/admin/subscriptions` | Subscription create form submission |
| 6 | GET | `/v1/admin/subscriptions?topic_id=` | Subscriptions list page (with optional topic filter) |
| 7 | GET | `/v1/admin/subscriptions/{id}` | Subscription detail page load |
| 8 | PATCH | `/v1/admin/subscriptions/{id}` | Subscription edit form submission; inline enable/disable toggle |
| 9 | DELETE | `/v1/admin/subscriptions/{id}` | Subscription delete button (with confirmation) |
| 10 | GET | `/v1/admin/config/version` | Health view polling (every 10s) |
| 11 | GET | `/healthz` | Health view polling (every 10s) |

### Error Response Handling
All API errors share the shape `{ error: string, message: string, details: object }`.

| HTTP Status | UI behavior |
|-------------|------------|
| 400 `VALIDATION_ERROR` | Map `details` to per-field error messages in the active form |
| 404 `NOT_FOUND` | Show "Not found" empty state on the page |
| 409 `CONFLICT` | Show inline conflict banner (e.g., "Delete subscriptions before deleting this topic") |
| 500 `INTERNAL_ERROR` | Show error toast with retry button |
| 503 `SERVICE_UNAVAILABLE` | Show "Service unavailable" banner; surface `Retry-After` if present |
| network error | Show "Cannot reach admin service" banner with retry |

---

## Framework Recommendation

**Recommendation: React + Vite (with TypeScript)**

### Justification

This project's constraints favor React + Vite over the alternatives for the following reasons:

**Why React + Vite and not Next.js:**
Next.js adds server-side rendering, file-system routing, and a Node.js server -- none of which are needed here. The Admin UI is a static SPA embedded in a Go binary via `embed.FS`. There is no server component, no SSR, and no dynamic routing that requires a Node.js process. Next.js would require an `npm run build` that produces a static export (`next export`), which loses most of Next.js's value proposition. Vite's production build produces a plain `dist/` directory that `embed.FS` can serve directly.

**Why React + Vite and not SvelteKit:**
SvelteKit also assumes a server runtime for its adapter model. A static adapter exists, but SvelteKit's primary strength is its server integration. The team is working in Go; minimizing frontend framework novelty reduces onboarding time. React's ecosystem maturity (TanStack Query for data fetching, React Router for routing) maps cleanly to this project's API-driven architecture.

**Why React + Vite and not Vue + Vite:**
Vue + Vite is a legitimate alternative. The deciding factor is TypeScript integration and ecosystem alignment. React's TypeScript support is more extensively battle-tested, and the specific libraries needed here -- TanStack Query for server state caching, React Hook Form for validated forms, and React Router for client-side routing -- are mature, well-typed, and well-documented.

**Core stack:**
- **React 18** + **TypeScript** -- component model and type safety.
- **Vite** -- fast local dev server with HMR; produces a `dist/` directory for embedding in the Go binary.
- **React Router v6** -- client-side routing (HashRouter to avoid server-side path config).
- **TanStack Query (React Query) v5** -- server state management, caching, background refetching, polling.
- **React Hook Form** -- form state, validation, and error mapping.
- **Zod** -- schema validation that mirrors backend validation rules; used with React Hook Form resolver.
- **Tailwind CSS** -- utility-first styling; no design system dependency; small output.

**Why HashRouter over BrowserRouter:**
The SPA is served from the Go admin service at `/`. Using `BrowserRouter` would require the Go server to serve `index.html` for all non-API routes. With `HashRouter`, all routing is handled client-side via the URL hash (`/#/topics/123`), and the Go server only needs a single static file handler. This avoids any backend routing configuration.

---

## Page / Route Map

All routes are prefixed with `#` (HashRouter). The root route redirects to `/topics`.

```
/                        → redirect to /topics
/topics                  → Topics list page
/topics/new              → Topic create form (inline on /topics or dedicated route)
/topics/:id              → Topic detail page (read-only fields + delete button)
/subscriptions           → Subscriptions list page (filterable by topic via ?topic_id= query param)
/subscriptions/new       → Subscription create form
/subscriptions/:id       → Subscription detail / edit page
/health                  → Operational status / health view
```

### Topics List Page (`/topics`)
- Fetches `GET /v1/admin/topics` on mount; auto-refreshes via TanStack Query (stale time 30s).
- Displays a table: Name, Partitions, Retention (hours), Created At, Actions.
- Actions per row: "View" (links to `/topics/:id`), "Delete" (confirmation dialog, calls `DELETE /v1/admin/topics/{id}`).
- "New Topic" button opens the Topic Create Form (either inline slide-over or navigates to `/topics/new`).
- Empty state: "No topics yet. Create your first topic."
- Loading state: skeleton rows.
- Error state: error banner with retry button.

### Topic Detail / Create Page (`/topics/:id` and `/topics/new`)
- Detail (`/topics/:id`): fetches `GET /v1/admin/topics/{id}`; displays all fields in a read-only layout (id, name, partitions, retention_hours, created_at); "Delete Topic" button with confirmation; "View Subscriptions" button (navigates to `/subscriptions?topic_id=:id`).
- Create (`/topics/new`): form with fields name (required), partitions (optional, default 6), retention_hours (optional, default 168); submits `POST /v1/admin/topics`; on 201, navigates to `/topics/:newId`; on 409, shows "A topic with this name already exists"; on 400, maps field errors.

### Subscriptions List Page (`/subscriptions`)
- Fetches `GET /v1/admin/subscriptions` (or with `?topic_id=` if filter is active) on mount.
- Topic filter: a dropdown populated from `GET /v1/admin/topics`; selecting a topic re-fetches with `?topic_id=`.
- Displays a table: Name, Topic Name, Enabled (badge), Target Endpoint, Created At, Actions.
- Actions per row: "View/Edit" (links to `/subscriptions/:id`), Enable/Disable toggle (calls `PATCH /v1/admin/subscriptions/{id}` with `{"enabled": true/false}`), "Delete" (confirmation dialog).
- "New Subscription" button navigates to `/subscriptions/new`.
- Empty state: "No subscriptions yet." (or "No subscriptions for this topic." when topic filter is active).
- Loading state: skeleton rows.

### Subscription Detail / Create / Edit Page (`/subscriptions/:id` and `/subscriptions/new`)
- Detail/Edit (`/subscriptions/:id`): fetches `GET /v1/admin/subscriptions/{id}`; displays immutable fields (id, name, topic name, created_at) in a read-only section; displays mutable fields in an editable form (filter key-value pairs, target_endpoint, target_method, retry policy fields, dlq_enabled, enabled); "Save Changes" submits `PATCH /v1/admin/subscriptions/{id}` with only the changed fields; "Delete Subscription" button with confirmation dialog calls `DELETE /v1/admin/subscriptions/{id}`.
- Create (`/subscriptions/new`): form with all required and optional fields; topic_id is a select dropdown populated from `GET /v1/admin/topics`; submits `POST /v1/admin/subscriptions`; on 201, navigates to `/subscriptions/:newId`; on 400, maps field-level errors; on 404 (bad topic_id), shows "Selected topic does not exist".

### Operational Status / Health View (`/health`)
- Polls `GET /healthz` every 10 seconds.
- Polls `GET /v1/admin/config/version` every 10 seconds.
- Displays: overall health badge (green "OK" or red "Degraded"), config version number, config last-updated timestamp.
- Link to Grafana (`http://localhost:3000`) for observability dashboards (opens in new tab).
- Link to Prometheus (`http://localhost:9090`) for raw metrics (opens in new tab).
- If `/healthz` returns non-200, show a "Service Degraded" banner with the last-known status.

---

## API Integration Plan

This section maps each of the 11 API endpoints to the specific page and component that calls it.

### `POST /v1/admin/topics` -- Create topic
- **Called by:** `TopicCreateForm` component (on the `/topics/new` page or slide-over from `/topics`).
- **Trigger:** form submit after client-side Zod validation passes.
- **On 201:** invalidate the `topics` TanStack Query cache; navigate to `/topics/:id` with the returned topic id.
- **On 400:** map `details` to field-level error messages via React Hook Form `setError`.
- **On 409:** display inline banner "A topic with this name already exists".
- **On 503:** display error toast "Admin service unavailable".

### `GET /v1/admin/topics` -- List topics
- **Called by:** `TopicsListPage` component (on `/topics`), and the topic dropdown in `SubscriptionCreateForm`.
- **TanStack Query key:** `['topics']`.
- **Stale time:** 30 seconds. Background refetch on window focus.
- **Polling:** not enabled (data is unlikely to change externally in the MVP; manual refresh button available).
- **On error:** error banner with "Reload" button that calls `refetch()`.

### `GET /v1/admin/topics/{id}` -- Topic detail
- **Called by:** `TopicDetailPage` component (on `/topics/:id`).
- **TanStack Query key:** `['topics', id]`.
- **Stale time:** 60 seconds.
- **On 404:** render `NotFoundState` component with message "Topic not found".

### `DELETE /v1/admin/topics/{id}` -- Delete topic
- **Called by:** `DeleteTopicButton` component (in `TopicsListPage` row actions and in `TopicDetailPage`).
- **Trigger:** user confirms in `ConfirmDialog`.
- **On 204:** invalidate `['topics']` cache; navigate to `/topics`.
- **On 409:** close dialog; show inline banner "This topic has active subscriptions. Delete all subscriptions before deleting the topic."
- **On 404:** show toast "Topic not found -- it may have already been deleted".

### `POST /v1/admin/subscriptions` -- Create subscription
- **Called by:** `SubscriptionCreateForm` component (on `/subscriptions/new`).
- **Trigger:** form submit after Zod validation.
- **On 201:** invalidate `['subscriptions']` cache; navigate to `/subscriptions/:id`.
- **On 400:** map `details` to field-level errors via React Hook Form `setError`.
- **On 404:** if `topic_id` is the missing resource, show "Selected topic does not exist".
- **On 409:** show inline banner "A subscription with this name already exists".

### `GET /v1/admin/subscriptions?topic_id=` -- List subscriptions
- **Called by:** `SubscriptionsListPage` component (on `/subscriptions`).
- **TanStack Query key:** `['subscriptions', { topicId }]` where `topicId` is undefined (all) or a UUID (filtered).
- **Stale time:** 30 seconds.
- **Topic filter interaction:** changing the topic dropdown updates the query key, which triggers a new fetch.
- **On error:** error banner with retry.

### `GET /v1/admin/subscriptions/{id}` -- Subscription detail
- **Called by:** `SubscriptionDetailPage` component (on `/subscriptions/:id`).
- **TanStack Query key:** `['subscriptions', id]`.
- **Stale time:** 30 seconds.
- **On 404:** render `NotFoundState` with message "Subscription not found".

### `PATCH /v1/admin/subscriptions/{id}` -- Update subscription (enable/disable and full edit)
- **Called by (full edit):** `SubscriptionEditForm` component within `SubscriptionDetailPage`. Only sends fields that have changed (partial update).
- **Called by (inline toggle):** `EnabledToggle` component in `SubscriptionsListPage` row actions. Sends `{"enabled": true}` or `{"enabled": false}`.
- **On 200:** invalidate `['subscriptions', id]` and `['subscriptions']` caches; show success toast.
- **On 400:** map field-level errors to form; for the inline toggle, show error toast.
- **On 404:** show "Subscription not found" toast and refresh the list.

### `DELETE /v1/admin/subscriptions/{id}` -- Delete subscription
- **Called by:** `DeleteSubscriptionButton` component (in list row actions and in `SubscriptionDetailPage`).
- **Trigger:** user confirms in `ConfirmDialog`.
- **On 204:** invalidate `['subscriptions']` cache; navigate to `/subscriptions`.
- **On 404:** show toast "Subscription not found -- it may have already been deleted".

### `GET /v1/admin/config/version` -- Polling for config changes
- **Called by:** `HealthView` component (on `/health`).
- **TanStack Query key:** `['config-version']`.
- **Polling interval:** 10 seconds (configured via `refetchInterval: 10000` in TanStack Query).
- **Displayed data:** `config_version` as an integer and `updated_at` as a formatted timestamp.
- **Not used to drive cache invalidation in the UI** for MVP -- the UI relies on its own 30-second stale time and manual refetch. Adding config-version-driven cache invalidation is a v2 enhancement.

### `GET /healthz` -- Health status display
- **Called by:** `HealthView` component (on `/health`) and the `GlobalHealthBadge` component in the navigation bar.
- **TanStack Query key:** `['healthz']`.
- **Polling interval:** 10 seconds.
- **`GlobalHealthBadge`:** a small green/red dot in the nav bar, always visible, that reflects the last known health status. If the poll fails (network error), the badge turns yellow (unknown).

---

## Component Hierarchy

The component tree below uses indentation to show parent/child containment. Shared utility components (Button, Badge, Spinner, Toast, ConfirmDialog) are omitted from the tree for clarity but are referenced by leaf components.

```
App
├── Layout
│   ├── NavBar
│   │   ├── NavLink ("Topics")
│   │   ├── NavLink ("Subscriptions")
│   │   ├── NavLink ("Health")
│   │   └── GlobalHealthBadge          -- polls GET /healthz every 10s
│   └── RouterOutlet (page content)
│
├── TopicsListPage                     -- GET /v1/admin/topics
│   ├── PageHeader ("Topics")
│   │   └── Button ("New Topic" → /topics/new)
│   ├── LoadingState | ErrorState | EmptyState
│   └── TopicsTable
│       └── TopicsTableRow (× N)
│           ├── TopicNameCell
│           ├── TopicPartitionsCell
│           ├── TopicRetentionCell
│           ├── TopicCreatedAtCell
│           └── TopicRowActions
│               ├── LinkButton ("View" → /topics/:id)
│               └── DeleteTopicButton  -- DELETE /v1/admin/topics/{id}
│                   └── ConfirmDialog
│
├── TopicDetailPage                    -- GET /v1/admin/topics/{id}
│   ├── PageHeader (topic name)
│   ├── LoadingState | NotFoundState | ErrorState
│   ├── TopicFieldsReadOnly
│   │   ├── FieldRow (id)
│   │   ├── FieldRow (name)
│   │   ├── FieldRow (partitions)
│   │   ├── FieldRow (retention_hours)
│   │   └── FieldRow (created_at)
│   └── TopicDetailActions
│       ├── LinkButton ("View Subscriptions" → /subscriptions?topic_id=:id)
│       └── DeleteTopicButton          -- DELETE /v1/admin/topics/{id}
│           └── ConfirmDialog
│
├── TopicCreatePage (/topics/new)      -- POST /v1/admin/topics
│   ├── PageHeader ("Create Topic")
│   └── TopicCreateForm
│       ├── TextInput (name, required, validated with Zod)
│       ├── NumberInput (partitions, optional)
│       ├── NumberInput (retention_hours, optional)
│       ├── ConflictBanner (shown on 409)
│       └── SubmitButton
│
├── SubscriptionsListPage              -- GET /v1/admin/subscriptions
│   ├── PageHeader ("Subscriptions")
│   │   └── Button ("New Subscription" → /subscriptions/new)
│   ├── TopicFilterDropdown            -- GET /v1/admin/topics (for options)
│   ├── LoadingState | ErrorState | EmptyState
│   └── SubscriptionsTable
│       └── SubscriptionsTableRow (× N)
│           ├── SubscriptionNameCell
│           ├── SubscriptionTopicCell
│           ├── EnabledBadge
│           ├── TargetEndpointCell
│           ├── CreatedAtCell
│           └── SubscriptionRowActions
│               ├── LinkButton ("View/Edit" → /subscriptions/:id)
│               ├── EnabledToggle      -- PATCH /v1/admin/subscriptions/{id}
│               └── DeleteSubscriptionButton -- DELETE /v1/admin/subscriptions/{id}
│                   └── ConfirmDialog
│
├── SubscriptionDetailPage             -- GET /v1/admin/subscriptions/{id}
│   ├── PageHeader (subscription name)
│   ├── LoadingState | NotFoundState | ErrorState
│   ├── SubscriptionImmutableFields
│   │   ├── FieldRow (id)
│   │   ├── FieldRow (name)
│   │   ├── FieldRow (topic name)
│   │   ├── FieldRow (created_at)
│   │   └── FieldRow (updated_at)
│   ├── SubscriptionEditForm           -- PATCH /v1/admin/subscriptions/{id}
│   │   ├── FilterEditor               (key-value pair list, add/remove rows)
│   │   ├── TextInput (target_endpoint)
│   │   ├── TextInput (target_method)
│   │   ├── NumberInput (retry_max_attempts)
│   │   ├── NumberInput (retry_initial_backoff_ms)
│   │   ├── NumberInput (retry_max_backoff_ms)
│   │   ├── NumberInput (retry_backoff_multiplier)
│   │   ├── Toggle (dlq_enabled)
│   │   ├── Toggle (enabled)
│   │   └── SubmitButton ("Save Changes")
│   └── DeleteSubscriptionButton       -- DELETE /v1/admin/subscriptions/{id}
│       └── ConfirmDialog
│
├── SubscriptionCreatePage (/subscriptions/new) -- POST /v1/admin/subscriptions
│   ├── PageHeader ("Create Subscription")
│   └── SubscriptionCreateForm
│       ├── TextInput (name, required)
│       ├── TopicSelectDropdown        -- GET /v1/admin/topics (for options)
│       ├── FilterEditor               (key-value pairs, optional)
│       ├── TextInput (target_endpoint, required)
│       ├── TextInput (target_method, required)
│       ├── NumberInput (retry_max_attempts)
│       ├── NumberInput (retry_initial_backoff_ms)
│       ├── NumberInput (retry_max_backoff_ms)
│       ├── NumberInput (retry_backoff_multiplier)
│       ├── Toggle (dlq_enabled, default true)
│       ├── Toggle (enabled, default true)
│       ├── ConflictBanner (shown on 409)
│       └── SubmitButton ("Create Subscription")
│
└── HealthView                         -- GET /healthz + GET /v1/admin/config/version
    ├── PageHeader ("System Health")
    ├── HealthStatusCard
    │   ├── StatusBadge (OK / Degraded)
    │   └── LastCheckedTimestamp
    ├── ConfigVersionCard
    │   ├── VersionNumber
    │   └── LastUpdatedTimestamp
    └── ExternalLinks
        ├── ExternalLink ("Grafana Dashboard" → http://localhost:3000)
        └── ExternalLink ("Prometheus Metrics" → http://localhost:9090)
```

---

## State / Data-Fetching Strategy

### Principle: server state lives in TanStack Query; local UI state lives in React component state.

There is no global client-side store (no Redux, no Zustand). All server data is managed exclusively by TanStack Query, which handles caching, background refetching, deduplication, and loading/error states. Local UI state (form inputs, dialog open/close, active topic filter) lives in the component that owns it.

### Query Cache Keys and Configuration

| Query key | Endpoint | Stale time | Refetch interval | Notes |
|-----------|----------|------------|-----------------|-------|
| `['topics']` | `GET /v1/admin/topics` | 30s | on window focus | Shared by TopicsListPage and SubscriptionCreateForm |
| `['topics', id]` | `GET /v1/admin/topics/{id}` | 60s | on window focus | |
| `['subscriptions', { topicId }]` | `GET /v1/admin/subscriptions` | 30s | on window focus | topicId is undefined (all) or a UUID |
| `['subscriptions', id]` | `GET /v1/admin/subscriptions/{id}` | 30s | on window focus | |
| `['healthz']` | `GET /healthz` | 0 | 10s | Always fresh; used by GlobalHealthBadge and HealthView |
| `['config-version']` | `GET /v1/admin/config/version` | 0 | 10s | Always fresh; used by HealthView |

### Mutations and Cache Invalidation

| Mutation | API call | Cache invalidated after success |
|----------|----------|--------------------------------|
| Create topic | `POST /v1/admin/topics` | `['topics']` |
| Delete topic | `DELETE /v1/admin/topics/{id}` | `['topics']`, `['topics', id]` |
| Create subscription | `POST /v1/admin/subscriptions` | `['subscriptions', { topicId: undefined }]` and `['subscriptions', { topicId: sub.topic_id }]` |
| Update subscription | `PATCH /v1/admin/subscriptions/{id}` | `['subscriptions', id]`, `['subscriptions']` (all keys) |
| Delete subscription | `DELETE /v1/admin/subscriptions/{id}` | `['subscriptions', id]`, `['subscriptions']` (all keys) |

All mutations are performed with `useMutation` from TanStack Query. On success, `queryClient.invalidateQueries` is called with the appropriate keys to trigger a background refetch. The UI transitions to the new state within one refetch cycle (typically under 1 second).

### Local Component State
- **Active topic filter** (on SubscriptionsListPage): `useState<string | undefined>` for the selected `topic_id`. Drives the query key.
- **Form state**: managed by React Hook Form. No global state.
- **Dialog open/close**: `useState<boolean>` in the button component that owns the dialog.
- **Toast notifications**: a global `ToastContext` (React context, not TanStack Query) provides `showToast(message, type)`. Toast state is ephemeral (auto-dismiss after 4 seconds) and does not need persistence.

### Polling Behavior
- `GlobalHealthBadge` and `HealthView` use `refetchInterval: 10_000` on their TanStack Query hooks. Polling is suspended when the browser tab is in the background (`refetchIntervalInBackground: false`) to reduce unnecessary requests.
- No other page polls; the 30-second stale time with window-focus refetch is sufficient for admin-frequency changes to topics and subscriptions.

---

## Error / Loading / Empty-State Behaviour

### Loading States
- **Table pages (Topics, Subscriptions):** render a skeleton table (3-5 placeholder rows with animated grey bars) while the initial fetch is in progress. The skeleton has the same column layout as the real table to prevent layout shift.
- **Detail pages (Topic detail, Subscription detail):** render a skeleton card with animated placeholder field rows.
- **Form pages (create/edit):** the form renders immediately (no data to load for create); for edit, the form is disabled with skeleton inputs while the current values are fetched, then hydrated when the query resolves.
- **Inline mutations (enable/disable toggle, delete button):** the triggering button shows a spinner and is disabled while the mutation is in flight.

### Error States
- **Query errors (network / 5xx):** an `ErrorBanner` component is rendered in place of the page content. It shows the error message and a "Reload" button that calls `refetch()`.
- **Mutation errors:** mapped per-status as described in the API Integration Plan. Field-level errors go to the form via React Hook Form `setError`. Page-level errors (409, 503) render an `InlineAlert` above the form. Network errors show a toast.
- **404 on detail pages:** render a `NotFoundState` component with a friendly message and a "Back to list" link.

### Empty States
- **Topics list (zero topics):** a centered illustration with the message "No topics yet. Create your first topic." and a "Create Topic" button.
- **Subscriptions list (zero subscriptions, no filter):** "No subscriptions yet. Create your first subscription." with a "Create Subscription" button.
- **Subscriptions list (zero subscriptions, topic filter active):** "No subscriptions for this topic." with a "Clear filter" link and a "Create Subscription" button pre-filled with the topic_id.

### Confirmation Dialogs for Destructive Actions
- All delete buttons and the disable toggle open a `ConfirmDialog` modal before the API call.
- Dialog content for topic delete: "Delete topic '{name}'? This cannot be undone. Ensure all subscriptions are removed first."
- Dialog content for subscription delete: "Delete subscription '{name}'? Delivery for this subscription will stop immediately."
- The confirm button in the dialog shows a spinner while the mutation is in flight and is disabled to prevent double-submit.

### 409 Conflict Handling (Topic Delete with Active Subscriptions)
- When `DELETE /v1/admin/topics/{id}` returns 409, the `ConfirmDialog` closes and an `InlineAlert` (warning style) appears on the topic detail page: "Cannot delete this topic -- it has active subscriptions. Go to Subscriptions and delete them first." The alert includes a link to `/subscriptions?topic_id=:id`.

---

## Local Dev Workflow

### Prerequisites
- Node.js >= 20 (LTS).
- npm >= 10.
- The docker-compose stack running (admin service must be reachable at `http://localhost:8080`).

### Running the Frontend Dev Server
```bash
# From the ui/ directory (or project root with workspace config)
npm install
npm run dev
# Dev server starts at http://localhost:5173 (Vite default)
```

### Proxy Configuration (Vite)
The Vite dev server is configured (in `vite.config.ts`) to proxy all API requests to the admin service:

```
proxy:
  /v1/admin → http://localhost:8080
  /healthz  → http://localhost:8080
```

This eliminates CORS issues during development. The SPA's `fetch` calls use relative paths (`/v1/admin/topics`), which work identically in dev (proxied by Vite) and in production (served by the admin service at :8080).

### Environment Variables
| Variable | Default | Description |
|----------|---------|-------------|
| `VITE_ADMIN_API_BASE` | `` (empty, uses relative paths) | Override to an absolute URL if the admin service is not at the same origin. Set to `http://localhost:8080` only when running the SPA against a remote admin service outside of Vite's proxy. |
| `VITE_GRAFANA_URL` | `http://localhost:3000` | URL linked in the Health view for Grafana. |
| `VITE_PROMETHEUS_URL` | `http://localhost:9090` | URL linked in the Health view for Prometheus. |

### Full Stack Local Dev
```bash
# Terminal 1: Start docker-compose (Kafka, admin, ingest, delivery)
docker compose -f deployments/docker-compose.yml --profile e2e up -d

# Terminal 2: Start frontend dev server
cd ui && npm install && npm run dev

# Open http://localhost:5173 in the browser
# Admin API available at http://localhost:8080
# Prometheus at http://localhost:9090
# Grafana at http://localhost:3000
```

### Production Build (for embedding in Go binary)
```bash
cd ui && npm run build
# Produces ui/dist/ directory
# The Go admin service uses //go:embed ui/dist/* to embed these files
# and serves them at the / route
```

The `dist/` directory must be committed or generated as part of the Go build step. A `Makefile` target (`make ui-build`) should run `npm run build` in the `ui/` directory before `go build ./cmd/admin/...`.

---

## Test Strategy

### Unit Tests (Vitest)
- **Target:** utility functions, validation schemas, API client wrappers, and data transformation helpers.
- **Framework:** Vitest (built into the Vite ecosystem; same config, no extra setup).
- **Scope:**
  - Zod schema validation: test that valid inputs pass and invalid inputs produce the correct field-level errors for each schema (topic name regex, subscription fields, filter constraints).
  - API client module (`src/api/`): mock `fetch` and assert that the correct URL, method, headers, and body are sent for each of the 11 endpoint calls; assert that errors are parsed correctly from the `{ error, message, details }` response shape.
  - Utility functions: date formatting, error message extraction from API responses, filter key-value pair serialization.
- **Command:** `npm run test` (runs Vitest in watch mode) or `npm run test:run` (single pass for CI).

### Component Tests (Vitest + React Testing Library)
- **Target:** individual React components in isolation; no router or TanStack Query provider required.
- **Framework:** Vitest + `@testing-library/react` + `@testing-library/user-event`.
- **Scope:**
  - `TopicCreateForm`: renders all fields; submitting with empty name shows validation error; submitting with valid data calls the mock `onSubmit` handler with the correct payload.
  - `SubscriptionEditForm`: hydrates with existing subscription data; changing the `enabled` toggle updates the form state; submitting calls `onSubmit` with only the changed fields (partial update semantics).
  - `FilterEditor`: adding a key-value pair appends a row; removing a pair removes the row; duplicate keys show an error.
  - `ConfirmDialog`: renders with the correct message; clicking "Cancel" closes without calling `onConfirm`; clicking "Confirm" calls `onConfirm`.
  - `EnabledBadge`: renders "Enabled" (green) for `true`, "Disabled" (grey) for `false`.
  - `GlobalHealthBadge`: renders green when the mock returns `{"status": "ok"}`; renders red when the mock returns a non-200 response.
  - `ErrorBanner`: renders the error message and the "Reload" button; clicking "Reload" calls the `onRetry` prop.
- **Command:** same as unit tests (`npm run test`).

### Integration Tests (Playwright)
- **Target:** full page flows in a real browser against a running stack (admin service + mocked or real backend).
- **Framework:** Playwright.
- **Approach:** run against the Vite dev server (proxying to the real admin service in the docker-compose stack) or against a mock service worker (MSW) for offline testing.
- **Scope:**
  - Topics list page: navigates to `/topics`, sees the topics table, clicks "New Topic", fills the form, submits, is redirected to the topic detail page.
  - Topic delete with conflict: clicks delete on a topic that has subscriptions; sees the 409 conflict message; the topic is not deleted.
  - Subscriptions list page: filters by topic via the dropdown; sees only subscriptions for that topic.
  - Subscription enable/disable: clicks the toggle in the list; the badge updates to reflect the new state.
  - Health view: navigates to `/health`; the health badge shows "OK"; the config version is a positive integer.
- **Command:** `npm run test:e2e` (runs Playwright against the local dev server with the docker-compose stack running).

### Mock Strategy for Tests
- **Unit and component tests:** `fetch` is mocked using Vitest's `vi.fn()` or MSW (Mock Service Worker) with in-process handlers. No real network calls.
- **Integration (Playwright) tests:** two modes:
  1. Against the real docker-compose stack (requires `docker compose up`); used for pre-merge validation.
  2. Against MSW in the browser (service worker intercepts all `/v1/admin/*` requests with canned responses); used for offline/CI testing without docker-compose.

---

## Implementation Tasks

### Task 1: Project Scaffold + Vite Config + CI Build Integration
- **Outcome:** `ui/` directory initialized with Vite + React + TypeScript template; Tailwind CSS configured; Zod and TanStack Query installed; Vite proxy config pointing to `:8080`; `npm run build` produces `ui/dist/`; `Makefile` target `ui-build` runs the build; Vitest configured with a sample passing test.
- **Files to create/modify:** `ui/package.json`, `ui/vite.config.ts`, `ui/tsconfig.json`, `ui/tailwind.config.ts`, `ui/index.html`, `Makefile` (add `ui-build` target)
- **Verification:**
  ```bash
  cd ui && npm install && npm run build
  # dist/ directory produced with index.html and assets/
  npm run test:run
  # Sample test passes
  ```
- **Suggested commit message:** `feat(ui): scaffold Vite + React + TypeScript project with Tailwind and TanStack Query`

### Task 2: API Client Layer + Zod Schemas
- **Outcome:** `src/api/` module with one function per API endpoint (typed inputs and outputs); all 11 endpoints covered; centralized `apiFetch` wrapper that normalizes errors into `{ error, message, details }` shape; Zod schemas for Topic, Subscription, and ConfigVersion response shapes; Zod schemas for all create/update form inputs (matching backend validation rules); unit tests for all API functions (with mocked `fetch`) and all Zod schemas.
- **Files to create/modify:** `ui/src/api/topics.ts`, `ui/src/api/subscriptions.ts`, `ui/src/api/health.ts`, `ui/src/api/client.ts`, `ui/src/schemas/topic.ts`, `ui/src/schemas/subscription.ts`, `ui/src/api/__tests__/topics.test.ts`, `ui/src/api/__tests__/subscriptions.test.ts`
- **Verification:**
  ```bash
  npm run test:run
  # All API and schema tests pass
  npm run build
  # TypeScript compiles without errors
  ```
- **Suggested commit message:** `feat(ui): API client layer with typed functions and Zod validation schemas`

### Task 3: Layout, Router, and Navigation Shell
- **Outcome:** React Router v6 `HashRouter` with all routes defined; `Layout` component with `NavBar` and `RouterOutlet`; `GlobalHealthBadge` in the nav polling `/healthz` every 10s; route-level code splitting (lazy imports for each page); placeholder page components for all routes; `ToastContext` provider; Tailwind-styled nav.
- **Files to create/modify:** `ui/src/main.tsx`, `ui/src/App.tsx`, `ui/src/components/Layout.tsx`, `ui/src/components/NavBar.tsx`, `ui/src/components/GlobalHealthBadge.tsx`, `ui/src/pages/*.tsx` (placeholder files), `ui/src/context/ToastContext.tsx`
- **Verification:**
  ```bash
  npm run dev
  # Browser opens; nav renders; clicking nav links changes the hash route; GlobalHealthBadge is green when admin is running
  npm run build
  # Build succeeds; no TypeScript errors
  ```
- **Suggested commit message:** `feat(ui): router shell with navigation, health badge, and toast context`

### Task 4: Topics Pages (List, Detail, Create) + Component Tests
- **Outcome:** Fully functional Topics list page (table, loading, error, empty states, delete with confirmation and 409 handling), Topic detail page (read-only fields, delete button, link to subscriptions), and Topic create page (form with validation, 201 redirect, 409 handling, 400 field errors). TanStack Query integration for all three data-fetching patterns. Component tests for `TopicCreateForm`, `DeleteTopicButton`, and `TopicsTable`.
- **Files to create/modify:** `ui/src/pages/TopicsListPage.tsx`, `ui/src/pages/TopicDetailPage.tsx`, `ui/src/pages/TopicCreatePage.tsx`, `ui/src/components/topics/*.tsx`, `ui/src/components/__tests__/TopicCreateForm.test.tsx`, `ui/src/components/__tests__/DeleteTopicButton.test.tsx`
- **Verification:**
  ```bash
  npm run test:run
  # Component tests pass
  npm run dev
  # Manual: create a topic, view its detail, delete it; verify 409 conflict message appears when subscriptions exist
  ```
- **Suggested commit message:** `feat(ui): topics list, detail, and create pages with full error handling`

### Task 5: Subscriptions Pages (List, Detail/Edit, Create) + Component Tests
- **Outcome:** Fully functional Subscriptions list page (table, topic filter dropdown, enable/disable inline toggle, delete), Subscription detail/edit page (immutable fields, editable form with FilterEditor, partial PATCH on save, delete), and Subscription create page (full form, topic select, validation). Component tests for `SubscriptionEditForm`, `FilterEditor`, `EnabledToggle`, and `SubscriptionsTable`.
- **Files to create/modify:** `ui/src/pages/SubscriptionsListPage.tsx`, `ui/src/pages/SubscriptionDetailPage.tsx`, `ui/src/pages/SubscriptionCreatePage.tsx`, `ui/src/components/subscriptions/*.tsx`, `ui/src/components/__tests__/SubscriptionEditForm.test.tsx`, `ui/src/components/__tests__/FilterEditor.test.tsx`, `ui/src/components/__tests__/EnabledToggle.test.tsx`
- **Verification:**
  ```bash
  npm run test:run
  # Component tests pass
  npm run dev
  # Manual: create a subscription, edit its filter, toggle enabled, delete it; verify topic filter dropdown works
  ```
- **Suggested commit message:** `feat(ui): subscriptions list, detail/edit, and create pages with full error handling`

### Task 6: Health View + End-to-End Playwright Tests
- **Outcome:** Health view page with polling for `/healthz` and `GET /v1/admin/config/version`, health status card, config version card, external links to Grafana and Prometheus. Playwright integration tests covering the topic create flow, topic delete 409 conflict, subscription enable/disable toggle, and health view display.
- **Files to create/modify:** `ui/src/pages/HealthView.tsx`, `ui/src/components/health/*.tsx`, `ui/playwright.config.ts`, `ui/tests/topics.spec.ts`, `ui/tests/subscriptions.spec.ts`, `ui/tests/health.spec.ts`
- **Verification:**
  ```bash
  docker compose -f deployments/docker-compose.yml --profile e2e up -d
  npm run dev &
  npm run test:e2e
  # All Playwright tests pass
  ```
- **Suggested commit message:** `feat(ui): health view with polling and Playwright integration tests`

### Task 7: Production Build Embedding in Go Admin Binary
- **Outcome:** `ui/dist/` is generated by `npm run build`; the Go admin service embeds `ui/dist` using `//go:embed` and serves it at `/`; API routes (prefixed `/v1/admin/` and `/healthz`) take precedence over the static file handler; `index.html` is served for all non-API paths to support client-side routing; `Makefile` target `build` depends on `ui-build`; the embedded UI is accessible at `http://localhost:8080/` in the running docker-compose stack.
- **Files to create/modify:** `internal/admin/ui_embed.go` (embed directive and static file handler), `Makefile` (update `build` target), `cmd/admin/main.go` (wire in static file handler)
- **Verification:**
  ```bash
  make build
  # Builds ui/dist/ then compiles admin binary with embedded assets
  docker compose -f deployments/docker-compose.yml --profile e2e up -d --build
  # Open http://localhost:8080 in browser; Topics page loads; API calls work
  curl http://localhost:8080/          # returns index.html (200)
  curl http://localhost:8080/v1/admin/topics  # returns topics JSON (200)
  ```
- **Suggested commit message:** `feat(admin): embed Admin UI static assets in Go binary`

---

# CLAUDE.md Contributions (do NOT write the file; propose content)

## From Frontend

### Coding Style
- All frontend code lives in `ui/`. Do not place TypeScript/JS/CSS files outside this directory.
- Use TypeScript strictly (`strict: true` in `tsconfig.json`). No `any` types.
- Component files: one component per file; file name matches the component name (PascalCase).
- API calls: all `fetch` calls go through `src/api/client.ts`'s `apiFetch` wrapper. Never call `fetch` directly in a component.
- Form validation: all forms use React Hook Form + Zod resolver. Never validate manually in `onChange` handlers.
- Error handling: never swallow errors silently. Every API error must result in a visible UI state (field error, inline alert, or toast).

### Dev Commands
```bash
cd ui && npm install         # install dependencies
npm run dev                  # start dev server at http://localhost:5173
npm run build                # production build to ui/dist/
npm run test:run             # run all unit + component tests (single pass)
npm run test                 # run tests in watch mode
npm run test:e2e             # run Playwright integration tests (requires docker-compose up)
npm run lint                 # ESLint check
npm run typecheck            # tsc --noEmit
```

### Before You Commit Checklist
- [ ] `npm run typecheck` passes (no TypeScript errors)
- [ ] `npm run lint` passes
- [ ] `npm run test:run` passes
- [ ] `npm run build` produces `ui/dist/` without errors
- [ ] New API endpoints have corresponding API client functions in `src/api/`
- [ ] New forms have Zod schemas matching the backend validation rules
- [ ] Destructive actions have a `ConfirmDialog` guard

### Guardrails
- No direct `fetch` calls in page or component files -- always use the `src/api/` module.
- No hardcoded URLs (use `VITE_*` env vars or relative paths).
- Do not add dependencies without justification; keep the bundle small.
- The `ui/dist/` directory must not be committed to the repository -- it is generated by `npm run build`. Add it to `.gitignore`.
- Do not add authentication/authorization UI in MVP -- the admin API has no auth for MVP.

---

# EXPLAIN.md Contributions (do NOT write the file; propose outline bullets)

## From Frontend

### Flow / Architecture
- The Admin UI is a React SPA compiled to static assets and embedded in the Go admin binary.
- In development, a Vite dev server proxies `/v1/admin/*` and `/healthz` to `http://localhost:8080`.
- In production, the Go admin service serves `ui/dist/` at `/` and the API at `/v1/admin/`.
- All server state is managed by TanStack Query; local UI state lives in component `useState` hooks.
- The UI surfaces system health by polling `/healthz` and `/v1/admin/config/version` every 10 seconds.

### Key Engineering Decisions + Tradeoffs
- React + Vite over Next.js: the UI is a static SPA embedded in a Go binary; SSR and a Node.js server add no value and complicate the embedding step.
- HashRouter over BrowserRouter: eliminates the need for server-side route handling in the Go admin service; the Go static file handler only needs to serve `index.html`.
- TanStack Query for server state: removes the need for a global store (Redux, Zustand) for data fetched from the API; caching, background refetch, and loading/error states are handled declaratively.
- Zod for schema validation: validation rules are defined once (in `src/schemas/`) and shared between form validation (React Hook Form resolver) and API response parsing; this mirrors the backend's validation rules and catches schema drift early.
- Direct `/metrics` scrape (not Prometheus UI): the Health view links to Grafana at `:3000` rather than embedding Prometheus panels; this avoids iframe embedding complexity and respects the DECISIONS.md scope constraint ("Admin UI is CRUD only. No operational dashboards -- use Grafana.").

### Limits of MVP + Next Steps
- No authentication/authorization in the UI (add login page + token management in v2).
- No real-time delivery status in the UI (add subscription event log view in v2; use Grafana for now).
- No pagination on topic/subscription lists (add `?limit=&offset=` support when counts grow).
- No audit log view (add changelog table query in v2).
- No dark mode (low priority for an internal admin tool; add in v2).
- Config-version-driven cache invalidation not implemented (v2 enhancement: if `config_version` changes, auto-invalidate topic/subscription caches without waiting for stale time).

### How to Run Locally + How to Validate
- Start the docker-compose stack: `docker compose --profile e2e up -d`.
- Start the frontend dev server: `cd ui && npm run dev`.
- Open `http://localhost:5173` in the browser.
- Create a topic, create a subscription, verify the list pages update.
- Toggle a subscription enabled/disabled; verify the badge updates.
- Navigate to `/health`; verify the status badge shows "OK" and the config version increments after any mutation.
- Run unit + component tests: `npm run test:run`.
- Run Playwright tests: `npm run test:e2e`.

---

READY FOR APPROVAL
