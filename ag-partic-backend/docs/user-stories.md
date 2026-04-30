# Frontend User Stories — AG Patric (Klaviyo → MySQL Sync Platform)

> **Context for the frontend developer:** This app is a SaaS data-integration platform. Users connect their Klaviyo account and a MySQL database, then run sync pipelines that copy Klaviyo customer profiles into MySQL. The hierarchy is: **User → Workspace → Project → Pipeline → Environment → Connection → Deployment → Run**.
>
> All API details, request/response schemas, and auth flows are in `docs/openapi.yaml` and `docs/frontend-handoff.md`.

---

## US-01 — Register & Log In

**As a new user**, I want to create an account and log in so that I can access the platform.

**Acceptance criteria:**
- Register form: `username` + `password` → `POST /api/users`
- Login form: `username` + `password` → `POST /api/login` → store the returned `token` (Bearer) in memory / localStorage for all subsequent requests
- On logout, call `POST /api/logout` and clear the stored token
- All protected pages redirect to login if no valid token is present

**Notes:**
- There is no email verification or password reset in v1 — username + password only
- The token is a plain string; send it as `Authorization: Bearer <token>` on every authenticated request

---

## US-02 — Create and Switch Workspaces

**As a logged-in user**, I want to create workspaces and switch between them so that I can organize projects by team or client.

**Acceptance criteria:**
- On first login, if the user has no workspace, prompt them to create one (`POST /api/workspaces`)
- Sidebar or top-nav shows a workspace switcher listing all workspaces from `GET /api/workspaces`
- Selecting a workspace navigates into its project list
- A "New Workspace" button is always accessible from the switcher

**Notes:**
- A workspace has only a `name` field at creation
- Workspaces are user-scoped; users only see their own

---

## US-03 — Create a Project

**As a workspace owner**, I want to create a project inside a workspace so that I can group related pipelines and environments together.

**Acceptance criteria:**
- Inside a workspace view, a "New Project" button opens a modal/form with a `name` field
- On submit: `POST /api/workspaces/{workspace_id}/projects`
- The backend auto-creates a default `klaviyo_profile_sync` pipeline — the frontend does **not** need to create it separately
- After creation, navigate into the new project's dashboard
- Project list (`GET /api/workspaces/{workspace_id}/projects`) shown as cards or a table

---

## US-04 — Set Up Environments

**As a project owner**, I want to create environments (e.g., "testing", "production") so that I can run syncs in isolation per stage.

**Acceptance criteria:**
- Inside a project, an "Environments" tab/section lists existing environments (`GET /api/projects/{project_id}/environments`)
- "New Environment" button → form with a `name` field → `POST /api/projects/{project_id}/environments`
- Environments are referenced throughout the app (connections, deployments, runs are all environment-scoped)
- Deleting or renaming environments is not in scope for v1

---

## US-05 — Connect Klaviyo (Private Key or OAuth)

**As a project owner**, I want to connect my Klaviyo account to an environment so that the pipeline can pull my customer profiles.

**Acceptance criteria:**

**Option A — Private key:**
- Form with `name` (label for this credential) + `api_key` (Klaviyo private key)
- Submit → `POST /api/projects/{project_id}/environments/{environment_id}/klaviyo/connect`

**Option B — OAuth:**
- "Connect via Klaviyo" button → `POST /api/projects/{project_id}/environments/{environment_id}/klaviyo/oauth/start` → open the returned `authorization_url` in a new tab or redirect
- After Klaviyo redirects back to the backend callback, the backend redirects the frontend to `frontend_redirect_url?connection_id=<id>&status=success` (or `status=error&message=…`)
- Frontend must handle this callback URL, display success/error, and refresh the connections list

**Both options land on:**
- A connections list view (`GET /api/projects/{project_id}/environments/{environment_id}/connections`) showing `name`, `auth_type`, and whether the connection is active or disconnected

**Notes:**
- `auth_type` is either `private_key` or `oauth`
- A disconnected connection shows a "Reconnect" button → `PATCH …/connections/{connection_id}` with a new `api_key` (private key only; OAuth reconnect restarts the OAuth flow)

---

## US-06 — Connect a MySQL Target Database

**As a project owner**, I want to add my MySQL database credentials to an environment so that synced profiles have somewhere to land.

**Acceptance criteria:**
- Same connections area as US-05, but via a "Add MySQL Connection" form
- Fields: `name`, `host`, `port`, `database`, `username`, `password`
- On submit: same `POST /api/projects/{project_id}/environments/{environment_id}/klaviyo/connect` endpoint but with MySQL fields populated (see `openapi.yaml` `ConnectionCreateRequest` schema)
- Connections list shows both Klaviyo and MySQL connections with their status

**Notes:**
- The connection object returned includes `mysql_host`, `mysql_port`, `mysql_database` when applicable
- Credentials are stored encrypted in Vault; the frontend never receives them back after creation

---

## US-07 — Deploy a Pipeline to an Environment

**As a project owner**, I want to publish a pipeline deployment to an environment so that I get a versioned, runnable configuration with an API key.

**Acceptance criteria:**
- Inside a project, navigate to the pipeline (`GET /api/projects/{project_id}/pipelines` — there is typically one per project)
- "Deploy" button opens a form: select `environment`, select `connection`, enter a `name` (deployment label)
- Submit → `POST /api/projects/{project_id}/pipelines/{pipeline_id}/deployments`
- Response includes `api_key` — display it **once** in a copy-to-clipboard modal with a warning that it won't be shown again
- Deployments list per environment (`GET /api/projects/{project_id}/environments/{environment_id}/deployments`) shows `name`, `version`, `created_at`

**Notes:**
- Each deployment gets an auto-incremented `version` number
- The `api_key` is used for external triggers (`POST /api/public/trigger` with `X-API-Key` header) — surface this as a "Webhook / API trigger" code snippet in the UI

---

## US-08 — Run a Sync Pipeline

**As a project owner**, I want to manually trigger a sync run from the UI so that I can immediately pull the latest Klaviyo profiles into MySQL.

**Acceptance criteria:**
- A "Run Now" button on the deployment detail page or pipeline view
- Triggers `POST /api/projects/{project_id}/pipelines/{pipeline_id}/execute` with `{ "environment_id": "…", "sync_type": "full" | "incremental" }`
- Response includes a `run_id` — immediately navigate to or open the run detail view
- `sync_type` defaults to `incremental` if a prior successful run exists; offer a toggle to force `full`

**Notes:**
- The backend decides `full` vs `incremental` based on prior runs, but the UI should still let the user choose
- The external API-key trigger (`POST /api/public/trigger`) is for automation; expose the curl/code snippet in the UI but do not build a UI trigger for it

---

## US-09 — Monitor Run Progress in Real Time

**As a user who triggered a sync**, I want to watch the run's progress so that I know when it completes and how many profiles were synced.

**Acceptance criteria:**
- Run detail page shows: `status` (badge: pending / running / completed / failed), `sync_type`, `total_profiles`, `total_upserted`, `progress_pct`, `started_at`, `completed_at`, `error_message` (if failed)
- While status is `pending` or `running`, poll `GET /api/projects/{project_id}/runs/{run_id}` every 3–5 seconds and update the UI without a full page reload
- A progress bar driven by `progress_pct` (0–100)
- Stop polling once status is `completed` or `failed`
- Show a human-readable duration: `completed_at - started_at`

**Notes:**
- There is no WebSocket in v1 — polling is the intended approach
- `error_message` is only populated on `failed` runs

---

## US-10 — View Run History

**As a project owner**, I want to see a history of all sync runs so that I can audit past executions and diagnose failures.

**Acceptance criteria:**
- "Runs" tab inside a project shows a paginated/scrollable table via `GET /api/projects/{project_id}/runs`
- Columns: `created_at`, `status` (colored badge), `sync_type`, `environment` name, `total_profiles`, `total_upserted`, `progress_pct`, duration
- Clicking a row navigates to the run detail page (US-09)
- Optional filter: by environment using `GET /api/projects/{project_id}/environments/{environment_id}/runs`
- Failed runs show their `error_message` inline or in an expandable row

**Notes:**
- The `run_id` in the URL makes individual runs deep-linkable
- Runs are returned newest-first from the API

---

## Appendix — Auth Header

Every request (except `POST /api/users`, `POST /api/login`, `GET /health`, `POST /api/public/trigger`) requires:

```
Authorization: Bearer <token>
```

The `POST /api/public/trigger` endpoint instead uses:

```
X-API-Key: <api_key>
```

## Appendix — Entity Hierarchy (quick reference)

```
User
 └── Workspace
      └── Project
           ├── Pipeline (auto-created, kind=klaviyo_profile_sync)
           ├── Environment (testing / production / …)
           │    ├── Connection (Klaviyo creds or MySQL creds)
           │    └── Deployment (pipeline × connection, gets an API key)
           └── SyncRun (execution record, tracks progress)
```
