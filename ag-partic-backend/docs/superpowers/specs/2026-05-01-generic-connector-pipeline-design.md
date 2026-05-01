# Generic Connector & Pipeline Refactor — Design Spec
_Date: 2026-05-01_

---

## Goal

Replace the hardwired Klaviyo→MySQL pipeline with a generic connector+pipeline system that supports any combination of Klaviyo and MySQL as source or destination. The Python FastAPI app manages configuration; the Go Temporal worker executes syncs via a connector registry pattern.

---

## Decisions

| Topic | Decision |
|-------|----------|
| Data mapping | Auto-propose based on field name/type match; user can override |
| MySQL destination table | Auto-created on first run from mapped schema |
| MySQL source incremental | User specifies a timestamp column in pipeline source config |
| Deployments | Kept — a pipeline can be deployed multiple times across environments, each with its own API key |

---

## Section 1 — Data Model

### `connectors` (replaces `connections`)

```sql
id             TEXT PRIMARY KEY
user_id        TEXT NOT NULL
project_id     TEXT
environment_id TEXT
name           TEXT NOT NULL
type           TEXT NOT NULL  -- "klaviyo" | "mysql"
vault_path     TEXT NOT NULL  -- Vault key holding secrets
config         JSONB          -- non-secret metadata (mysql: host/port/db; klaviyo: empty)
created_at     TIMESTAMPTZ
disconnected_at TIMESTAMPTZ
```

**Vault secrets layout:**
- Klaviyo API key: `{ "api_key": "..." }` or `{ "access_token": "...", "refresh_token": "...", "expires_at": "..." }`
- MySQL: `{ "host": "...", "port": 3306, "database": "...", "username": "...", "password": "..." }`

### `pipelines` (expanded)

```sql
id                    TEXT PRIMARY KEY
user_id               TEXT NOT NULL
project_id            TEXT
environment_id        TEXT
name                  TEXT NOT NULL
source_connector_id   TEXT REFERENCES connectors(id)
dest_connector_id     TEXT REFERENCES connectors(id)
source_config         JSONB  -- { "table_name": "tbl", "incremental_column": "updated_at" }
dest_config           JSONB  -- { "table_name": "tbl" }
field_mappings        JSONB  -- [{ "source_field": "email", "dest_field": "email", "dest_type": "string" }]
created_at            TIMESTAMPTZ
updated_at            TIMESTAMPTZ
```

`source_config` and `dest_config` are connector-type-specific:
- **Klaviyo source**: no extra config needed (table/field structure is fixed by the API)
- **MySQL source**: `table_name` (required), `incremental_column` (optional)
- **Klaviyo dest**: no extra config (profiles API is the fixed target)
- **MySQL dest**: `table_name` (required; auto-created if absent)

### `deployments` — unchanged structure

Still references `pipeline_id`. A deployment publishes a pipeline for external triggering with a static API key. Multiple deployments per pipeline are allowed (e.g. per environment).

### `sync_runs` — unchanged

Status, progress counters, temporal IDs. `pipeline_id` column added.

---

## Section 2 — Python API Surface

### Connectors domain (`/api/connectors`)

Replaces the old `/api/connections` and `/api/klaviyo/connect` routes.

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/connectors` | Create connector. Body: `{ name, type, credentials, config }` |
| GET | `/api/connectors` | List connectors for user |
| GET | `/api/connectors/{id}` | Get one |
| PATCH | `/api/connectors/{id}` | Update name or credentials |
| DELETE | `/api/connectors/{id}` | Soft-delete (sets disconnected_at) |
| POST | `/api/connectors/{id}/test` | Test connection — returns `{ ok: true }` or `{ ok: false, error }` |
| GET | `/api/connectors/{id}/schema` | Discover schema — returns `{ fields: [{ name, type, nullable }] }` |

Nested variants under projects/environments follow the same pattern as the old connections domain.

**OAuth flow** (Klaviyo only) stays as separate routes since it requires redirects:
- `POST /api/klaviyo/oauth/start` → returns redirect URL
- `GET /api/klaviyo/oauth/callback` → exchanges code, stores token in Vault, creates connector record

**Create connector body by type:**

Klaviyo (API key):
```json
{ "name": "My Klaviyo", "type": "klaviyo", "credentials": { "api_key": "pk_..." } }
```

MySQL:
```json
{
  "name": "Prod MySQL",
  "type": "mysql",
  "credentials": { "host": "...", "port": 3306, "database": "...", "username": "...", "password": "..." }
}
```

Credentials are written to Vault; only non-secret `config` (host, port, database) is stored in PostgreSQL for display.

### Pipelines domain (`/api/pipelines`)

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/pipelines` | Create pipeline |
| GET | `/api/pipelines` | List |
| GET | `/api/pipelines/{id}` | Get |
| PATCH | `/api/pipelines/{id}` | Update mapping/config/name |
| DELETE | `/api/pipelines/{id}` | Delete |
| POST | `/api/pipelines/{id}/discover` | Run schema discovery; returns proposed `field_mappings` |
| POST | `/api/pipelines/{id}/execute` | Trigger a sync run |

Nested under projects:
- `GET /api/projects/{id}/pipelines`
- `POST /api/projects/{id}/pipelines`
- `GET /api/projects/{id}/pipelines/{pid}`
- etc.

**Create pipeline body:**
```json
{
  "name": "Klaviyo to MySQL",
  "source_connector_id": "conn_xxx",
  "dest_connector_id": "conn_yyy",
  "source_config": { "incremental_column": null },
  "dest_config": { "table_name": "klaviyo_profiles" },
  "field_mappings": [
    { "source_field": "email", "dest_field": "email", "dest_type": "string" },
    { "source_field": "first_name", "dest_field": "first_name", "dest_type": "string" }
  ]
}
```

**Schema discovery** (`POST /api/pipelines/{id}/discover`):
Python fetches credentials from Vault for both source and destination connectors, queries their schemas directly (no Temporal needed — one-shot synchronous operation), and returns:
```json
{
  "source_fields": [{ "name": "email", "type": "string" }],
  "dest_fields": [{ "name": "email", "type": "string" }],
  "proposed_mappings": [{ "source_field": "email", "dest_field": "email", "dest_type": "string" }]
}
```
Mapping proposal: match by identical field name + compatible type. Unmatched source fields are listed but unmapped.

**Schema discovery per connector type:**
- Klaviyo: fixed known schema (id, email, phone_number, first_name, last_name, external_id, created, updated + any custom properties reported by the first profile page)
- MySQL source: `INFORMATION_SCHEMA.COLUMNS WHERE table_name = source_config.table_name`
- MySQL dest: same query if table exists; empty list if it doesn't (auto-create will happen on first run)

### Deployments — mostly unchanged

`POST /api/deployments` now takes `pipeline_id` (instead of `connection_id`). Returns API key. Everything else is the same.

### Runs — unchanged routes

`POST /api/pipelines/{id}/execute` maps through `RunController.execute_pipeline(pipeline_id)`. Builds `SyncRequest` from pipeline + connector records and starts `SyncWorkflow`.

Internal worker callbacks (`/api/internal/runs/{id}/started` etc.) are unchanged.

### Removed routes

- `POST /api/klaviyo/connect` — replaced by `POST /api/connectors` with `type=klaviyo`
- All `/api/connections/*` routes — replaced by `/api/connectors/*`
- `POST /api/execute` (old simple execute with connection_id) — replaced by pipeline-based execute

---

## Section 3 — Go Temporal Worker

### Connector Interface

```go
// internal/connectors/connector.go

type Config struct {
    Type      string          // "klaviyo" | "mysql"
    VaultPath string
    RawConfig json.RawMessage // non-secret metadata from PostgreSQL config column
}

type Field struct {
    Name     string
    Type     string // "string" | "integer" | "float" | "boolean" | "datetime"
    Nullable bool
}

type Schema struct {
    Fields []Field
}

type FieldMapping struct {
    SourceField string
    DestField   string
    DestType    string
}

type Record map[string]interface{}

type PageResult struct {
    Records    []Record
    NextCursor string
}

type SourceConfig struct {
    TableName         string `json:"table_name"`           // MySQL source only
    IncrementalColumn string `json:"incremental_column"`   // MySQL source only
}

type DestConfig struct {
    TableName string `json:"table_name"` // MySQL dest only
}

type Connector interface {
    Test(ctx context.Context) error
    DiscoverSchema(ctx context.Context, srcCfg SourceConfig) (Schema, error)
    CountRecords(ctx context.Context, srcCfg SourceConfig, since string) (int64, error)
    ReadPage(ctx context.Context, srcCfg SourceConfig, cursor, since string) (PageResult, error)
    EnsureDestSchema(ctx context.Context, destCfg DestConfig, schema Schema, mappings []FieldMapping) error
    WriteBatch(ctx context.Context, destCfg DestConfig, schema Schema, mappings []FieldMapping, records []Record) (int64, error)
}
```

### Registry

```go
// internal/connectors/registry.go

type Factory func(vault *vaultstore.Store, cfg Config) Connector

var factories = map[string]Factory{}

func Register(connType string, f Factory) { factories[connType] = f }

func Get(vault *vaultstore.Store, cfg Config) (Connector, error) {
    f, ok := factories[cfg.Type]
    if !ok {
        return nil, fmt.Errorf("unknown connector type: %s", cfg.Type)
    }
    return f(vault, cfg), nil
}
```

Implementations registered in `init()` from their own packages:
- `internal/connectors/klaviyo/klaviyo.go`
- `internal/connectors/mysql/mysql.go`

### Generic Activities

```go
// internal/activities/connector_activities.go

func TestConnector(ctx context.Context, cfg connectors.Config) error
func DiscoverSchema(ctx context.Context, cfg connectors.Config, srcCfg connectors.SourceConfig) (connectors.Schema, error)
func CountSourceRecords(ctx context.Context, cfg connectors.Config, srcCfg connectors.SourceConfig, since string) (int64, error)
func ReadSourcePage(ctx context.Context, cfg connectors.Config, srcCfg connectors.SourceConfig, cursor, since string) (connectors.PageResult, error)
func EnsureDestSchema(ctx context.Context, cfg connectors.Config, destCfg connectors.DestConfig, schema connectors.Schema, mappings []connectors.FieldMapping) error
func WriteDestBatch(ctx context.Context, cfg connectors.Config, destCfg connectors.DestConfig, schema connectors.Schema, mappings []connectors.FieldMapping, records []connectors.Record) (int64, error)
```

Run-status activities (`MarkRunStarted`, `MarkRunCompleted`, `MarkRunFailed`, `UpdateRunProgress`, `SetRunKlaviyoTotal`) are unchanged — they still POST to FastAPI internal endpoints.

### Generic Workflow

```go
// internal/workflows/sync.go

type SyncRequest struct {
    RunID          string
    SyncType       string // "full" | "incremental"
    SinceTimestamp string
    Cursor         string
    TotalFetched   int64
    TotalUpserted  int64

    SourceConnector connectors.Config
    SourceConfig    connectors.SourceConfig
    DestConnector   connectors.Config
    DestConfig      connectors.DestConfig
    Schema          connectors.Schema
    FieldMappings   []connectors.FieldMapping
}

func SyncWorkflow(ctx workflow.Context, req SyncRequest) (SyncResult, error)
```

Workflow logic (mirrors current KlaviyoSyncWorkflow, now generic):
1. On first execution (`Cursor == ""`):
   - `MarkRunStarted`
   - `EnsureDestSchema`
   - `CountSourceRecords` → `SetRunKlaviyoTotal` (non-fatal)
2. Loop with pipelined fetch+write:
   - Check history size → `ContinueAsNew` if near limit
   - `ReadSourcePage` (async)
   - Drain previous `WriteDestBatch`
   - `UpdateRunProgress`
   - Await page result
   - Start new `WriteDestBatch` (async)
   - Break when `NextCursor == ""`
3. `MarkRunCompleted`

`KlaviyoSyncWorkflow` is **deleted**. `SyncWorkflow` is registered under the same Temporal task queue.

**Backward compat**: any in-flight `KlaviyoSyncWorkflow` runs at deploy time are allowed to complete (old activities remain registered for one release cycle, then removed).

### Klaviyo Connector Implementation

- `Test`: `GET /api/profiles?page[size]=1` — 200 = ok
- `DiscoverSchema`: fixed set of standard fields + fetch one profile to collect custom property keys
- `CountRecords`: `GET /api/profiles` with `filter=greater-or-equal(updated,since)` → total count from meta
- `ReadPage`: existing `FetchProfilePage` logic moved here
- `EnsureDestSchema`: no-op (Klaviyo is API-driven, no schema to create)
- `WriteBatch`: `POST /api/profiles/import-jobs` or individual upserts (Klaviyo as destination)

### MySQL Connector Implementation

- `Test`: `SELECT 1`
- `DiscoverSchema`: `INFORMATION_SCHEMA.COLUMNS WHERE TABLE_NAME = srcCfg.TableName`
- `CountRecords`: `SELECT COUNT(*) FROM table WHERE incremental_column > since`
- `ReadPage`: `SELECT * FROM table WHERE ... ORDER BY pk LIMIT 500 OFFSET cursor`  (cursor is integer offset)
- `EnsureDestSchema`: `CREATE TABLE IF NOT EXISTS` from schema + mappings
- `WriteBatch`: existing `UpsertProfilesBatch` logic generalised to any record shape; uses `INSERT ... ON DUPLICATE KEY UPDATE`

---

## Section 4 — Python → Temporal Handoff

When a sync is triggered, Python now passes the full connector configs into the workflow:

```python
payload = {
    "RunID": run["id"],
    "SyncType": sync_type,
    "SinceTimestamp": since_timestamp,
    "SourceConnector": {
        "Type": source_connector["type"],
        "VaultPath": source_connector["vault_path"],
        "RawConfig": source_connector["config"],
    },
    "SourceConfig": pipeline["source_config"],
    "DestConnector": {
        "Type": dest_connector["type"],
        "VaultPath": dest_connector["vault_path"],
        "RawConfig": dest_connector["config"],
    },
    "DestConfig": pipeline["dest_config"],
    "Schema": ...,          # derived from field_mappings at trigger time
    "FieldMappings": pipeline["field_mappings"],
}
await temporal.start_workflow("SyncWorkflow", payload, id=workflow_id, task_queue=cfg.temporal_task_queue)
```

---

## Section 5 — Auth Model (unchanged)

| Surface | Mechanism |
|---------|-----------|
| User-facing API | `Authorization: Bearer <token>` |
| External trigger | `X-API-Key` (deployment key) |
| Worker callbacks | `X-Worker-Token` (shared secret) |

---

## Section 6 — Migration Strategy

This is a breaking change to the data model. The old `connections` table is replaced by `connectors`. Steps:

1. Add new `connectors`, update `pipelines`, update `deployments` columns in a single migration.
2. Old `sync_runs` rows keep their data; add `pipeline_id` nullable column.
3. Old `connections` data is not migrated automatically — existing users re-enter credentials (acceptable for a demo/dev system).
4. Remove old domain files: `app/domains/connections/`, `app/domains/klaviyo/` (merge into `app/domains/connectors/`).
5. Go: register `SyncWorkflow`, keep `KlaviyoSyncWorkflow` registered for one deploy cycle then delete.

---

## File Map — What Changes

### Python (add/replace)
- `app/domains/connectors/` — new domain (api, controller, repo) replacing `connections` + `klaviyo`
- `app/domains/pipelines/` — expanded from current thin pipelines concept
- `app/repositories/connectors.py` — replaces `connections.py`
- `app/repositories/pipelines.py` — expanded
- `app/repositories/migrations.py` — new migration for schema changes

### Go (add/replace)
- `internal/connectors/connector.go` — interface + types
- `internal/connectors/registry.go` — factory registry
- `internal/connectors/klaviyo/klaviyo.go` — Klaviyo implementation
- `internal/connectors/mysql/mysql.go` — MySQL implementation
- `internal/activities/connector_activities.go` — generic activities
- `internal/workflows/sync.go` — replaces `klaviyo_sync.go`
- `cmd/worker/main.go` — register `SyncWorkflow`, register all new activities

### Deleted
- `internal/activities/klaviyo.go`, `mysql.go`, `connections.go` (absorbed into connector implementations)
- `internal/workflows/klaviyo_sync.go` (after transition period)
- `app/domains/connections/`, `app/domains/klaviyo/`
- `internal/klaviyooauth/oauth.go` → moved into `internal/connectors/klaviyo/`
