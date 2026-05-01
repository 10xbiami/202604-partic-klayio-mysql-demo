# Temporal.io Klaviyo-to-MySQL Profile Sync

The Temporal worker remains implemented in Go.

Current boundary:

- FastAPI is the source of truth for users, workspaces, projects, connections, deployments, runs, credentials writes, and all master PostgreSQL writes.
- APISIX is the public gateway for client applications.
- The Go Temporal worker registers and executes the Klaviyo sync workflow.
- The worker receives the Vault path in the workflow input, reads connection credentials from Vault, runs the pipeline activities, and reports run status/progress back to FastAPI through protected internal API endpoints.
- The worker no longer imports the master database package and no longer connects to the master PostgreSQL database.
- The Go Vault client used by the worker is read-only from the worker code path.

Go worker files:

```text
cmd/worker/main.go
internal/workflows/klaviyo_sync.go
internal/activities/
internal/config/config.go
internal/vaultstore/store.go
internal/klaviyooauth/oauth.go
```

FastAPI starts the workflow and owns master DB records. Worker callbacks use:

```text
POST /api/internal/runs/{run_id}/started
POST /api/internal/runs/{run_id}/completed
POST /api/internal/runs/{run_id}/failed
POST /api/internal/runs/{run_id}/klaviyo-total
POST /api/internal/runs/{run_id}/progress
```

Each callback requires `X-Worker-Token`.
