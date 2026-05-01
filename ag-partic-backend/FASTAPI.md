# FastAPI Backend — API Overview

## Architecture in One Line

APISix gateway → **FastAPI (Python)** handles all HTTP — **Go Temporal worker** runs the sync jobs.

---

## What's Exposed Publicly (via APISix)

APISix forwards `GET /`, `GET /health`, and all `/api/*` to the FastAPI container on port 8080.
Nothing else is reachable from outside.

---

## API Surface

### Auth
Register, login, logout. Login returns a bearer token used on all subsequent requests.

### Workspaces
Create and list workspaces. A workspace groups projects under one owner.

### Projects + Pipelines + Environments
Projects hold pipelines (what to sync) and environments (where to sync to). CRUD on all three.

### Connections
A connection is credentials for one source or distination. Credentials are stored in Vault; only metadata lives in PostgreSQL. Supports listing, creating, and disconnecting.

### Klaviyo
Two ways to connect a Klaviyo account:
- **Direct API key** — `POST /api/klaviyo/connect`
- **OAuth flow** — `POST /api/klaviyo/oauth/start` → redirect → callback stores the token

### Deployments
A deployment pairs a pipeline with a connection and issues a static **API key**. That key is what external callers use to trigger syncs without a user session.
- Create a deployment → receive a one-time `api_key`
- List / get / delete deployments
- Nested variants under `/api/projects/{id}/...` for project-scoped deployments

### Runs (execute a sync)
Two ways to kick off a Klaviyo → MySQL sync:

| Caller | Endpoint | Auth |
|--------|----------|------|
| Logged-in user (project pipeline) | `POST /api/projects/{id}/pipelines/{id}/execute` | Bearer token |
| External system / cron | `POST /api/trigger` | `X-API-Key` (deployment key) |

All three resolve to the same internal `start_sync` path.

### Health
`GET /health` — returns 200, no auth.

---

## App → Temporal (outbound)

When a sync is triggered the API:

1. Creates a `sync_run` record in PostgreSQL (status: `queued`).
2. Calls `temporal.start_workflow` .
3. Passes the payload: user/project/pipeline/environment/connection IDs, Vault path for credentials, run ID, sync type (`full` or `incremental`), and an optional `since_timestamp` for incremental runs.
4. Returns **202** immediately with `run_id` and `workflow_id`. The sync runs asynchronously.

Connection to Temporal is established once on first use (`get_temporal_client`) and reused for the lifetime of the process.

---

## Temporal → App (inbound callbacks)

The Go worker has no database access of its own. Instead it calls back to the FastAPI `/api/internal/*` endpoints to update run state. All calls are authenticated with a shared `X-Worker-Token` header.

| Callback | What it does |
|----------|--------------|
| `POST /api/internal/runs/{id}/started` | Marks run as `running`, records start time |
| `POST /api/internal/runs/{id}/klaviyo-total` | Stores total profile count fetched from Klaviyo |
| `POST /api/internal/runs/{id}/progress` | Live progress update (profiles fetched / upserted so far) |
| `POST /api/internal/runs/{id}/completed` | Marks run `completed`, stores final counts |
| `POST /api/internal/runs/{id}/failed` | Marks run `failed`, stores error message |

These endpoints are on the same FastAPI server but are not routed through APISix to the outside — they are only reachable inside the  network.

