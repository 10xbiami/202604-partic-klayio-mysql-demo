# Generic Connector & Pipeline Refactor — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the hardwired Klaviyo→MySQL pipeline with a generic connector+pipeline system supporting Klaviyo↔MySQL in any direction.

**Architecture:** Python FastAPI manages connectors (Klaviyo/MySQL, CRUD+test+schema) and pipelines (source connector + destination connector + field mappings). Go Temporal worker uses a connector registry pattern — `SyncWorkflow` dispatches to typed connector implementations (Klaviyo, MySQL) via a shared `Connector` interface, supporting all four combos in full or incremental mode.

**Tech Stack:** Python 3.12 / FastAPI / psycopg3 / httpx / pymysql · Go 1.22 / Temporal SDK / go-sql-driver/mysql

**Spec:** `docs/superpowers/specs/2026-05-01-generic-connector-pipeline-design.md`

---

## Phase A — Python Data Layer

### Task 1: Add pymysql to requirements + DB migration

**Files:**
- Modify: `requirements.txt`
- Modify: `app/repositories/migrations.py`

- [ ] **Step 1: Add pymysql dependency**

In `requirements.txt`, append:
```
pymysql==1.1.1
```

- [ ] **Step 2: Add migration statements to `app/repositories/migrations.py`**

The `migrate()` method appends statements to a list. Add the following after the last `"CREATE INDEX IF NOT EXISTS idx_deployments_environment_id..."` line and before the closing `]`:

```python
            # ── connectors (replaces the combined connections concept) ──────────
            """CREATE TABLE IF NOT EXISTS connectors (
                id text PRIMARY KEY,
                user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
                project_id text NULL REFERENCES projects(id) ON DELETE CASCADE,
                environment_id text NULL REFERENCES environments(id) ON DELETE CASCADE,
                name text NOT NULL,
                type text NOT NULL,
                vault_path text NOT NULL,
                config jsonb NOT NULL DEFAULT '{}',
                created_at timestamptz NOT NULL DEFAULT now(),
                disconnected_at timestamptz NULL
            )""",
            "CREATE INDEX IF NOT EXISTS idx_connectors_user_id ON connectors(user_id)",
            "CREATE INDEX IF NOT EXISTS idx_connectors_environment_id ON connectors(environment_id)",
            # ── expand pipelines with connector references and mapping ──────────
            "ALTER TABLE pipelines DROP CONSTRAINT IF EXISTS pipelines_project_id_kind_key",
            "ALTER TABLE pipelines DROP COLUMN IF EXISTS kind",
            "ALTER TABLE pipelines ADD COLUMN IF NOT EXISTS source_connector_id text NULL REFERENCES connectors(id) ON DELETE SET NULL",
            "ALTER TABLE pipelines ADD COLUMN IF NOT EXISTS dest_connector_id text NULL REFERENCES connectors(id) ON DELETE SET NULL",
            "ALTER TABLE pipelines ADD COLUMN IF NOT EXISTS source_config jsonb NOT NULL DEFAULT '{}'",
            "ALTER TABLE pipelines ADD COLUMN IF NOT EXISTS dest_config jsonb NOT NULL DEFAULT '{}'",
            "ALTER TABLE pipelines ADD COLUMN IF NOT EXISTS field_mappings jsonb NOT NULL DEFAULT '[]'",
            "ALTER TABLE pipelines ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now()",
            # ── deployments: make connection_id nullable (new ones use pipelines with connectors) ──
            "ALTER TABLE deployments ALTER COLUMN connection_id DROP NOT NULL",
            # ── sync_runs: add connector_id, make connection_id nullable ────────
            "ALTER TABLE sync_runs ADD COLUMN IF NOT EXISTS connector_id text NULL REFERENCES connectors(id) ON DELETE SET NULL",
            "ALTER TABLE sync_runs ALTER COLUMN connection_id DROP NOT NULL",
            # ── oauth_states: add connector_id for new OAuth→connector flow ─────
            "ALTER TABLE oauth_states ADD COLUMN IF NOT EXISTS connector_id text NOT NULL DEFAULT ''",
            "ALTER TABLE oauth_states ADD COLUMN IF NOT EXISTS connector_type text NOT NULL DEFAULT 'klaviyo'",
```

- [ ] **Step 3: Verify migration runs cleanly**

```bash
cd ag-partic-backend && docker compose up -d postgres && sleep 3
docker compose run --rm api python -c "
from app.config import load_config
from app.repositories import Store
cfg = load_config()
s = Store(cfg.master_database_url)
s.migrate()
print('migration ok')
s.close()
"
```
Expected output: `migration ok`

- [ ] **Step 4: Commit**

```bash
git add ag-partic-backend/requirements.txt ag-partic-backend/app/repositories/migrations.py
git commit -m "feat: add connectors table + expand pipelines schema"
```

---

### Task 2: Connectors repository

**Files:**
- Create: `app/repositories/connectors.py`
- Modify: `app/repositories/store.py`

- [ ] **Step 1: Create `app/repositories/connectors.py`**

```python
from __future__ import annotations

import json
from typing import Any

from .shared import NotFound
from .store import _new_id, _now


class ConnectorRepository:
    def create_connector(self, data: dict[str, Any]) -> dict[str, Any]:
        id_ = _new_id()
        config = json.dumps(data.get("config") or {})
        with self.pool.connection() as conn:
            conn.execute(
                """INSERT INTO connectors (id, user_id, project_id, environment_id, name, type, vault_path, config)
                   VALUES (%s, %s, %s, %s, %s, %s, %s, %s)""",
                (id_, data["user_id"], data.get("project_id") or None,
                 data.get("environment_id") or None, data["name"],
                 data["type"], data["vault_path"], config),
            )
        return self.get_connector(data["user_id"], id_)

    def get_connector(self, user_id: str, connector_id: str) -> dict[str, Any]:
        with self.pool.connection() as conn:
            row = conn.execute(
                "SELECT * FROM connectors WHERE id = %s AND user_id = %s",
                (connector_id, user_id),
            ).fetchone()
        if not row:
            raise NotFound()
        return dict(row)

    def list_connectors(self, user_id: str) -> list[dict[str, Any]]:
        with self.pool.connection() as conn:
            rows = conn.execute(
                "SELECT * FROM connectors WHERE user_id = %s ORDER BY created_at DESC",
                (user_id,),
            ).fetchall()
        return [dict(r) for r in rows]

    def list_connectors_by_environment(self, user_id: str, environment_id: str) -> list[dict[str, Any]]:
        with self.pool.connection() as conn:
            rows = conn.execute(
                "SELECT * FROM connectors WHERE user_id = %s AND environment_id = %s ORDER BY created_at DESC",
                (user_id, environment_id),
            ).fetchall()
        return [dict(r) for r in rows]

    def update_connector(self, user_id: str, connector_id: str, data: dict[str, Any]) -> dict[str, Any]:
        with self.pool.connection() as conn:
            row = conn.execute(
                "SELECT id FROM connectors WHERE id = %s AND user_id = %s",
                (connector_id, user_id),
            ).fetchone()
            if not row:
                raise NotFound()
            sets, vals = [], []
            if "name" in data:
                sets.append("name = %s"); vals.append(data["name"])
            if "vault_path" in data:
                sets.append("vault_path = %s"); vals.append(data["vault_path"])
            if "config" in data:
                sets.append("config = %s"); vals.append(json.dumps(data["config"]))
            if sets:
                vals += [connector_id, user_id]
                conn.execute(f"UPDATE connectors SET {', '.join(sets)} WHERE id = %s AND user_id = %s", vals)
        return self.get_connector(user_id, connector_id)

    def disconnect_connector(self, user_id: str, connector_id: str) -> None:
        with self.pool.connection() as conn:
            result = conn.execute(
                "UPDATE connectors SET disconnected_at = now() WHERE id = %s AND user_id = %s AND disconnected_at IS NULL",
                (connector_id, user_id),
            )
            if result.rowcount == 0:
                raise NotFound()

    def delete_connector(self, user_id: str, connector_id: str) -> None:
        with self.pool.connection() as conn:
            result = conn.execute(
                "DELETE FROM connectors WHERE id = %s AND user_id = %s",
                (connector_id, user_id),
            )
            if result.rowcount == 0:
                raise NotFound()
```

- [ ] **Step 2: Add helper functions to `app/repositories/store.py` if not already present, and wire in ConnectorRepository**

Open `app/repositories/store.py`. The current file is:
```python
from __future__ import annotations

from psycopg.rows import dict_row
from psycopg_pool import ConnectionPool

from .auth import AuthRepository
from .connections import ConnectionRepository
from .deployments import DeploymentRepository
from .migrations import MigrationRepository
from .oauth_states import OAuthStateRepository
from .projects import ProjectRepository
from .runs import RunRepository
from .shared import NotFound
from .workspaces import WorkspaceRepository


class Store(
    MigrationRepository,
    AuthRepository,
    WorkspaceRepository,
    ProjectRepository,
    ConnectionRepository,
    OAuthStateRepository,
    RunRepository,
    DeploymentRepository,
):
    def __init__(self, dsn: str) -> None:
        self.pool = ConnectionPool(dsn, min_size=1, max_size=10, kwargs={"row_factory": dict_row})

    def close(self) -> None:
        self.pool.close()
```

Replace with:
```python
from __future__ import annotations

from psycopg.rows import dict_row
from psycopg_pool import ConnectionPool

from .auth import AuthRepository
from .connectors import ConnectorRepository
from .connections import ConnectionRepository
from .deployments import DeploymentRepository
from .migrations import MigrationRepository
from .oauth_states import OAuthStateRepository
from .pipelines import PipelineRepository
from .projects import ProjectRepository
from .runs import RunRepository
from .shared import NotFound
from .workspaces import WorkspaceRepository


class Store(
    MigrationRepository,
    AuthRepository,
    WorkspaceRepository,
    ProjectRepository,
    ConnectorRepository,
    ConnectionRepository,
    OAuthStateRepository,
    RunRepository,
    DeploymentRepository,
    PipelineRepository,
):
    def __init__(self, dsn: str) -> None:
        self.pool = ConnectionPool(dsn, min_size=1, max_size=10, kwargs={"row_factory": dict_row})

    def close(self) -> None:
        self.pool.close()
```

Note: `PipelineRepository` will be created in Task 3. Add the import now (it will cause an ImportError until Task 3 is done — that's fine, complete both tasks before restarting the app).

- [ ] **Step 3: Add `_new_id` and `_now` helpers to `app/repositories/shared.py`**

Open `app/repositories/shared.py` and check if `_new_id` is already defined there or in another file. The tokens module has `new_id`. For repositories we'll import from tokens:

In `app/repositories/connectors.py`, replace the import line:
```python
from .store import _new_id, _now
```
with:
```python
from ..tokens import new_id as _new_id
```
And remove the `_now` reference (use `DEFAULT now()` in SQL instead, which is already done above).

- [ ] **Step 4: Commit**

```bash
git add ag-partic-backend/app/repositories/connectors.py ag-partic-backend/app/repositories/store.py
git commit -m "feat: add connectors repository"
```

---

### Task 3: Pipelines repository (expanded)

**Files:**
- Create: `app/repositories/pipelines.py`

- [ ] **Step 1: Create `app/repositories/pipelines.py`**

```python
from __future__ import annotations

import json
from typing import Any

from ..tokens import new_id as _new_id
from .shared import NotFound


class PipelineRepository:
    def create_pipeline(self, data: dict[str, Any]) -> dict[str, Any]:
        id_ = _new_id()
        with self.pool.connection() as conn:
            conn.execute(
                """INSERT INTO pipelines
                   (id, project_id, owner_user_id, name,
                    source_connector_id, dest_connector_id,
                    source_config, dest_config, field_mappings)
                   VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)""",
                (
                    id_,
                    data.get("project_id") or None,
                    data["user_id"],
                    data["name"],
                    data.get("source_connector_id") or None,
                    data.get("dest_connector_id") or None,
                    json.dumps(data.get("source_config") or {}),
                    json.dumps(data.get("dest_config") or {}),
                    json.dumps(data.get("field_mappings") or []),
                ),
            )
        return self.get_pipeline(data["user_id"], id_)

    def get_pipeline(self, user_id: str, pipeline_id: str) -> dict[str, Any]:
        with self.pool.connection() as conn:
            row = conn.execute(
                "SELECT * FROM pipelines WHERE id = %s AND owner_user_id = %s",
                (pipeline_id, user_id),
            ).fetchone()
        if not row:
            raise NotFound()
        return dict(row)

    def list_pipelines(self, user_id: str) -> list[dict[str, Any]]:
        with self.pool.connection() as conn:
            rows = conn.execute(
                "SELECT * FROM pipelines WHERE owner_user_id = %s ORDER BY created_at DESC",
                (user_id,),
            ).fetchall()
        return [dict(r) for r in rows]

    def list_project_pipelines(self, user_id: str, project_id: str) -> list[dict[str, Any]]:
        with self.pool.connection() as conn:
            rows = conn.execute(
                "SELECT * FROM pipelines WHERE owner_user_id = %s AND project_id = %s ORDER BY created_at DESC",
                (user_id, project_id),
            ).fetchall()
        return [dict(r) for r in rows]

    def update_pipeline(self, user_id: str, pipeline_id: str, data: dict[str, Any]) -> dict[str, Any]:
        row = self.get_pipeline(user_id, pipeline_id)
        _ = row  # confirms ownership
        sets, vals = ["updated_at = now()"], []
        for col in ("name", "source_connector_id", "dest_connector_id"):
            if col in data:
                sets.append(f"{col} = %s"); vals.append(data[col] or None)
        for col in ("source_config", "dest_config", "field_mappings"):
            if col in data:
                sets.append(f"{col} = %s"); vals.append(json.dumps(data[col]))
        if len(sets) > 1:
            vals += [pipeline_id, user_id]
            with self.pool.connection() as conn:
                conn.execute(
                    f"UPDATE pipelines SET {', '.join(sets)} WHERE id = %s AND owner_user_id = %s",
                    vals,
                )
        return self.get_pipeline(user_id, pipeline_id)

    def delete_pipeline(self, user_id: str, pipeline_id: str) -> None:
        with self.pool.connection() as conn:
            result = conn.execute(
                "DELETE FROM pipelines WHERE id = %s AND owner_user_id = %s",
                (pipeline_id, user_id),
            )
            if result.rowcount == 0:
                raise NotFound()
```

- [ ] **Step 2: Commit**

```bash
git add ag-partic-backend/app/repositories/pipelines.py
git commit -m "feat: add pipelines repository with connector references"
```

---

## Phase B — Python Connectors Domain

### Task 4: Connectors CRUD API

**Files:**
- Create: `app/domains/connectors/__init__.py`
- Create: `app/domains/connectors/repo.py`
- Create: `app/domains/connectors/controller.py`
- Create: `app/domains/connectors/api.py`

- [ ] **Step 1: Create `app/domains/connectors/__init__.py`**

```python
```
(empty)

- [ ] **Step 2: Create `app/domains/connectors/repo.py`**

```python
from __future__ import annotations

from ...repositories.store import NotFound, Store


class ConnectorRepo:
    def __init__(self, store: Store) -> None:
        self._s = store

    def create(self, data: dict) -> dict:
        return self._s.create_connector(data)

    def get(self, user_id: str, connector_id: str) -> dict:
        return self._s.get_connector(user_id, connector_id)

    def list_all(self, user_id: str) -> list[dict]:
        return self._s.list_connectors(user_id)

    def update(self, user_id: str, connector_id: str, data: dict) -> dict:
        return self._s.update_connector(user_id, connector_id, data)

    def delete(self, user_id: str, connector_id: str) -> None:
        return self._s.delete_connector(user_id, connector_id)
```

- [ ] **Step 3: Create `app/domains/connectors/controller.py`**

```python
from __future__ import annotations

import asyncio
from typing import Any

import httpx
import pymysql
from fastapi import Request, Response

from ...common import auth_context, error, get_secrets, get_store, json_body, json_response
from ...repositories.store import NotFound
from ...tokens import new_id
from ...vault import VaultStore
from .repo import ConnectorRepo

ALLOWED_TYPES = {"klaviyo", "mysql"}
KLAVIYO_API_VERSION = "2024-10-15"
KLAVIYO_BASE = "https://a.klaviyo.com"


def _vault_path_for(user_id: str, connector_id: str) -> str:
    return f"secret/connectors/{user_id}/{connector_id}"


def _public(conn: dict) -> dict:
    cfg = conn.get("config") or {}
    out: dict[str, Any] = {
        "id": conn["id"],
        "name": conn["name"],
        "type": conn["type"],
        "created_at": conn.get("created_at"),
        "disconnected_at": conn.get("disconnected_at"),
        "project_id": conn.get("project_id") or "",
        "environment_id": conn.get("environment_id") or "",
    }
    if conn["type"] == "mysql":
        out["host"] = cfg.get("host", "")
        out["port"] = cfg.get("port", 3306)
        out["database"] = cfg.get("database", "")
    return out


class ConnectorController:
    def __init__(self, request: Request) -> None:
        self.request = request
        self.repo = ConnectorRepo(get_store(request))
        self.secrets: VaultStore = get_secrets(request)

    async def create(self) -> Any:
        try:
            body = await json_body(
                self.request,
                {"name", "type", "credentials", "project_id", "environment_id"},
            )
        except ValueError as exc:
            return error(400, str(exc))
        name = str(body.get("name") or "").strip()
        ctype = str(body.get("type") or "").strip().lower()
        credentials = body.get("credentials") or {}
        if not name:
            return error(400, "name is required")
        if ctype not in ALLOWED_TYPES:
            return error(400, f"type must be one of: {sorted(ALLOWED_TYPES)}")
        if not isinstance(credentials, dict):
            return error(400, "credentials must be an object")

        user_id = auth_context(self.request)["user_id"]
        connector_id = new_id()
        vault_path = _vault_path_for(user_id, connector_id)

        # Validate required credential fields per type
        if ctype == "klaviyo":
            if not credentials.get("api_key"):
                return error(400, "credentials.api_key is required for klaviyo")
            self.secrets.write(vault_path, {"api_key": credentials["api_key"]})
            config: dict = {}
        elif ctype == "mysql":
            for f in ("host", "port", "database", "username", "password"):
                if not credentials.get(f) and f != "port":
                    return error(400, f"credentials.{f} is required for mysql")
            self.secrets.write(vault_path, {
                "host": credentials["host"],
                "port": int(credentials.get("port") or 3306),
                "database": credentials["database"],
                "username": credentials["username"],
                "password": credentials["password"],
            })
            config = {
                "host": credentials["host"],
                "port": int(credentials.get("port") or 3306),
                "database": credentials["database"],
            }

        conn = self.repo.create({
            "id": connector_id,  # pass pre-generated id
            "user_id": user_id,
            "project_id": str(body.get("project_id") or ""),
            "environment_id": str(body.get("environment_id") or ""),
            "name": name,
            "type": ctype,
            "vault_path": vault_path,
            "config": config,
        })
        return json_response(201, _public(conn))

    async def list_all(self) -> Any:
        user_id = auth_context(self.request)["user_id"]
        conns = self.repo.list_all(user_id)
        return {"connectors": [_public(c) for c in conns]}

    async def get(self, connector_id: str) -> Any:
        user_id = auth_context(self.request)["user_id"]
        try:
            return _public(self.repo.get(user_id, connector_id))
        except NotFound:
            return error(404, "connector not found")

    async def update(self, connector_id: str) -> Any:
        user_id = auth_context(self.request)["user_id"]
        try:
            body = await json_body(self.request, {"name", "credentials"})
        except ValueError as exc:
            return error(400, str(exc))
        try:
            existing = self.repo.get(user_id, connector_id)
        except NotFound:
            return error(404, "connector not found")

        update_data: dict = {}
        if body.get("name"):
            update_data["name"] = str(body["name"]).strip()
        if body.get("credentials"):
            creds = body["credentials"]
            self.secrets.write(existing["vault_path"], creds)
            if existing["type"] == "mysql":
                update_data["config"] = {
                    "host": creds.get("host", (existing.get("config") or {}).get("host")),
                    "port": int(creds.get("port") or (existing.get("config") or {}).get("port") or 3306),
                    "database": creds.get("database", (existing.get("config") or {}).get("database")),
                }
        updated = self.repo.update(user_id, connector_id, update_data)
        return _public(updated)

    async def delete(self, connector_id: str) -> Any:
        user_id = auth_context(self.request)["user_id"]
        try:
            self.repo.delete(user_id, connector_id)
        except NotFound:
            return error(404, "connector not found")
        return Response(status_code=204)

    async def test(self, connector_id: str) -> Any:
        user_id = auth_context(self.request)["user_id"]
        try:
            conn = self.repo.get(user_id, connector_id)
        except NotFound:
            return error(404, "connector not found")
        creds = self.secrets.read(conn["vault_path"])
        try:
            if conn["type"] == "klaviyo":
                result = await asyncio.get_event_loop().run_in_executor(
                    None, _test_klaviyo, creds.get("api_key") or creds.get("access_token", "")
                )
            elif conn["type"] == "mysql":
                result = await asyncio.get_event_loop().run_in_executor(
                    None, _test_mysql, creds
                )
            else:
                return error(400, f"unknown connector type: {conn['type']}")
        except Exception as exc:
            return json_response(200, {"ok": False, "error": str(exc)})
        if result:
            return json_response(200, {"ok": True})
        return json_response(200, {"ok": False, "error": "connection failed"})

    async def schema(self, connector_id: str) -> Any:
        """Discover source schema — returns field list for this connector."""
        user_id = auth_context(self.request)["user_id"]
        try:
            conn = self.repo.get(user_id, connector_id)
        except NotFound:
            return error(404, "connector not found")
        creds = self.secrets.read(conn["vault_path"])
        cfg = conn.get("config") or {}
        # table_name query param required for MySQL
        table_name = self.request.query_params.get("table") or ""
        try:
            if conn["type"] == "klaviyo":
                fields = await asyncio.get_event_loop().run_in_executor(
                    None, _discover_klaviyo, creds.get("api_key") or creds.get("access_token", "")
                )
            elif conn["type"] == "mysql":
                if not table_name:
                    return error(400, "table query parameter is required for mysql connector schema discovery")
                fields = await asyncio.get_event_loop().run_in_executor(
                    None, _discover_mysql, creds, cfg.get("database", ""), table_name
                )
            else:
                return error(400, f"unknown connector type: {conn['type']}")
        except Exception as exc:
            return error(502, f"schema discovery failed: {exc}")
        return {"connector_id": connector_id, "fields": fields}


# ── sync helpers (run in thread executor) ──────────────────────────────────

def _test_klaviyo(api_key: str) -> bool:
    resp = httpx.get(
        f"{KLAVIYO_BASE}/api/profiles/",
        params={"page[size]": "1"},
        headers={"Authorization": f"Klaviyo-API-Key {api_key}", "revision": KLAVIYO_API_VERSION},
        timeout=10,
    )
    return resp.status_code == 200


def _test_mysql(creds: dict) -> bool:
    conn = pymysql.connect(
        host=creds["host"],
        port=int(creds.get("port") or 3306),
        database=creds["database"],
        user=creds["username"],
        password=creds["password"],
        connect_timeout=5,
    )
    conn.ping()
    conn.close()
    return True


def _discover_klaviyo(api_key: str) -> list[dict]:
    base = [
        {"name": "id", "type": "string", "nullable": False},
        {"name": "email", "type": "string", "nullable": True},
        {"name": "phone_number", "type": "string", "nullable": True},
        {"name": "first_name", "type": "string", "nullable": True},
        {"name": "last_name", "type": "string", "nullable": True},
        {"name": "external_id", "type": "string", "nullable": True},
        {"name": "created", "type": "datetime", "nullable": True},
        {"name": "updated", "type": "datetime", "nullable": True},
    ]
    # Fetch one profile to discover custom properties
    try:
        resp = httpx.get(
            f"{KLAVIYO_BASE}/api/profiles/",
            params={"page[size]": "1"},
            headers={"Authorization": f"Klaviyo-API-Key {api_key}", "revision": KLAVIYO_API_VERSION},
            timeout=10,
        )
        if resp.status_code == 200:
            profiles = resp.json().get("data") or []
            if profiles:
                props = (profiles[0].get("attributes") or {}).get("properties") or {}
                known = {f["name"] for f in base}
                for key, val in props.items():
                    if key not in known:
                        base.append({"name": key, "type": _infer_type(val), "nullable": True})
    except Exception:
        pass
    return base


def _discover_mysql(creds: dict, database: str, table_name: str) -> list[dict]:
    conn = pymysql.connect(
        host=creds["host"],
        port=int(creds.get("port") or 3306),
        database=database,
        user=creds["username"],
        password=creds["password"],
        connect_timeout=5,
    )
    try:
        with conn.cursor(pymysql.cursors.DictCursor) as cur:
            cur.execute(
                "SELECT COLUMN_NAME, DATA_TYPE, IS_NULLABLE "
                "FROM INFORMATION_SCHEMA.COLUMNS "
                "WHERE TABLE_SCHEMA = %s AND TABLE_NAME = %s "
                "ORDER BY ORDINAL_POSITION",
                (database, table_name),
            )
            rows = cur.fetchall()
    finally:
        conn.close()
    if not rows:
        raise ValueError(f"table '{table_name}' not found in database '{database}'")
    return [
        {
            "name": r["COLUMN_NAME"],
            "type": _mysql_type(r["DATA_TYPE"]),
            "nullable": r["IS_NULLABLE"] == "YES",
        }
        for r in rows
    ]


def _mysql_type(data_type: str) -> str:
    dt = data_type.lower()
    if dt in ("varchar", "char", "text", "tinytext", "mediumtext", "longtext", "enum", "set"):
        return "string"
    if dt in ("int", "integer", "bigint", "smallint", "mediumint", "tinyint"):
        return "integer"
    if dt in ("float", "double", "decimal", "numeric", "real"):
        return "float"
    if dt in ("datetime", "timestamp", "date"):
        return "datetime"
    if dt == "bit":
        return "boolean"
    return "string"


def _infer_type(val: object) -> str:
    if isinstance(val, bool):
        return "boolean"
    if isinstance(val, int):
        return "integer"
    if isinstance(val, float):
        return "float"
    return "string"
```

> **Note on create with pre-generated id:** The `ConnectorRepository.create_connector` currently generates its own id with `_new_id()`. Update `app/repositories/connectors.py` so that if `data` contains `"id"`, it uses that value instead of generating a new one:
> ```python
> id_ = data.get("id") or _new_id()
> ```

- [ ] **Step 4: Create `app/domains/connectors/api.py`**

```python
from fastapi import APIRouter, Request

from .controller import ConnectorController

router = APIRouter()


@router.post("/api/connectors")
async def create_connector(request: Request):
    return await ConnectorController(request).create()


@router.get("/api/connectors")
async def list_connectors(request: Request):
    return await ConnectorController(request).list_all()


@router.get("/api/connectors/{connector_id}")
async def get_connector(request: Request, connector_id: str):
    return await ConnectorController(request).get(connector_id)


@router.patch("/api/connectors/{connector_id}")
async def update_connector(request: Request, connector_id: str):
    return await ConnectorController(request).update(connector_id)


@router.delete("/api/connectors/{connector_id}")
async def delete_connector(request: Request, connector_id: str):
    return await ConnectorController(request).delete(connector_id)


@router.post("/api/connectors/{connector_id}/test")
async def test_connector(request: Request, connector_id: str):
    return await ConnectorController(request).test(connector_id)


@router.get("/api/connectors/{connector_id}/schema")
async def connector_schema(request: Request, connector_id: str):
    return await ConnectorController(request).schema(connector_id)
```

- [ ] **Step 5: Commit**

```bash
git add ag-partic-backend/app/domains/connectors/
git commit -m "feat: add connectors domain with CRUD, test, and schema discovery"
```

---

## Phase C — Python Pipelines Domain

### Task 5: Pipelines CRUD + schema discovery + execute

**Files:**
- Modify: `app/domains/pipelines/api.py`
- Modify or create: `app/domains/pipelines/controller.py`
- Modify or create: `app/domains/pipelines/__init__.py`

- [ ] **Step 1: Overwrite `app/domains/pipelines/__init__.py`**

```python
```
(empty — same as before)

- [ ] **Step 2: Overwrite `app/domains/pipelines/controller.py`**

```python
from __future__ import annotations

import asyncio
import json
from typing import Any

from fastapi import Request, Response

from ...common import (
    auth_context,
    error,
    get_cfg,
    get_secrets,
    get_store,
    get_temporal_client,
    json_body,
    json_response,
)
from ...repositories.store import NotFound
from ...tokens import new_id
from ..connectors.controller import _discover_klaviyo, _discover_mysql
from ..runs.repo import RunRepo


class PipelineController:
    def __init__(self, request: Request) -> None:
        self.request = request
        self.store = get_store(request)
        self.secrets = get_secrets(request)

    def _require_pipeline(self, user_id: str, pipeline_id: str) -> dict:
        try:
            return self.store.get_pipeline(user_id, pipeline_id)
        except NotFound:
            return None  # type: ignore

    async def create(self) -> Any:
        try:
            body = await json_body(
                self.request,
                {"name", "source_connector_id", "dest_connector_id",
                 "source_config", "dest_config", "field_mappings", "project_id"},
            )
        except ValueError as exc:
            return error(400, str(exc))
        name = str(body.get("name") or "").strip()
        src_id = str(body.get("source_connector_id") or "")
        dst_id = str(body.get("dest_connector_id") or "")
        if not name:
            return error(400, "name is required")
        if not src_id or not dst_id:
            return error(400, "source_connector_id and dest_connector_id are required")
        user_id = auth_context(self.request)["user_id"]
        # Verify connectors exist and belong to user
        try:
            self.store.get_connector(user_id, src_id)
            self.store.get_connector(user_id, dst_id)
        except NotFound:
            return error(404, "one or more connectors not found")
        pipeline = self.store.create_pipeline({
            "user_id": user_id,
            "project_id": str(body.get("project_id") or ""),
            "name": name,
            "source_connector_id": src_id,
            "dest_connector_id": dst_id,
            "source_config": body.get("source_config") or {},
            "dest_config": body.get("dest_config") or {},
            "field_mappings": body.get("field_mappings") or [],
        })
        return json_response(201, _public(pipeline))

    async def list_all(self) -> Any:
        user_id = auth_context(self.request)["user_id"]
        return {"pipelines": [_public(p) for p in self.store.list_pipelines(user_id)]}

    async def list_project(self, project_id: str) -> Any:
        user_id = auth_context(self.request)["user_id"]
        return {"project_id": project_id, "pipelines": [_public(p) for p in self.store.list_project_pipelines(user_id, project_id)]}

    async def get(self, pipeline_id: str) -> Any:
        user_id = auth_context(self.request)["user_id"]
        try:
            return _public(self.store.get_pipeline(user_id, pipeline_id))
        except NotFound:
            return error(404, "pipeline not found")

    async def update(self, pipeline_id: str) -> Any:
        user_id = auth_context(self.request)["user_id"]
        try:
            await json_body(
                self.request,
                {"name", "source_connector_id", "dest_connector_id",
                 "source_config", "dest_config", "field_mappings"},
            )
        except ValueError as exc:
            return error(400, str(exc))
        body = await self.request.json()
        try:
            updated = self.store.update_pipeline(user_id, pipeline_id, body)
        except NotFound:
            return error(404, "pipeline not found")
        return _public(updated)

    async def delete(self, pipeline_id: str) -> Any:
        user_id = auth_context(self.request)["user_id"]
        try:
            self.store.delete_pipeline(user_id, pipeline_id)
        except NotFound:
            return error(404, "pipeline not found")
        return Response(status_code=204)

    async def discover(self, pipeline_id: str) -> Any:
        """Run schema discovery on source+dest connectors and propose field mappings."""
        user_id = auth_context(self.request)["user_id"]
        try:
            pipeline = self.store.get_pipeline(user_id, pipeline_id)
        except NotFound:
            return error(404, "pipeline not found")

        src = self.store.get_connector(user_id, pipeline["source_connector_id"])
        dst = self.store.get_connector(user_id, pipeline["dest_connector_id"])
        src_creds = self.secrets.read(src["vault_path"])
        dst_creds = self.secrets.read(dst["vault_path"])
        src_cfg = pipeline.get("source_config") or {}
        dst_cfg = pipeline.get("dest_config") or {}

        try:
            src_fields = await _get_fields(src, src_creds, src_cfg)
            dst_fields = await _get_fields(dst, dst_creds, dst_cfg)
        except Exception as exc:
            return error(502, f"schema discovery failed: {exc}")

        proposed = _propose_mappings(src_fields, dst_fields)
        return {
            "pipeline_id": pipeline_id,
            "source_fields": src_fields,
            "dest_fields": dst_fields,
            "proposed_mappings": proposed,
        }

    async def execute(self, pipeline_id: str) -> Any:
        """Trigger a sync run for this pipeline."""
        from ..runs.controller import RunController
        user_id = auth_context(self.request)["user_id"]
        try:
            pipeline = self.store.get_pipeline(user_id, pipeline_id)
        except NotFound:
            return error(404, "pipeline not found")
        try:
            body = await json_body(self.request, {"sync_type"})
        except ValueError as exc:
            return error(400, str(exc))
        sync_type = str(body.get("sync_type") or "full")
        return await RunController(self.request).start_pipeline_sync(user_id, pipeline, sync_type)


async def _get_fields(connector: dict, creds: dict, cfg: dict) -> list[dict]:
    ctype = connector["type"]
    if ctype == "klaviyo":
        api_key = creds.get("api_key") or creds.get("access_token", "")
        return await asyncio.get_event_loop().run_in_executor(None, _discover_klaviyo, api_key)
    elif ctype == "mysql":
        table_name = cfg.get("table_name", "")
        db = (connector.get("config") or {}).get("database", "")
        if not table_name:
            return []  # dest table may not exist yet — return empty
        return await asyncio.get_event_loop().run_in_executor(
            None, _discover_mysql, creds, db, table_name
        )
    return []


def _propose_mappings(src_fields: list[dict], dst_fields: list[dict]) -> list[dict]:
    dst_by_name = {f["name"].lower(): f for f in dst_fields}
    mappings = []
    for sf in src_fields:
        key = sf["name"].lower()
        if key in dst_by_name:
            mappings.append({
                "source_field": sf["name"],
                "dest_field": dst_by_name[key]["name"],
                "dest_type": dst_by_name[key]["type"],
            })
        else:
            # Include unmapped source fields so user can manually assign
            mappings.append({
                "source_field": sf["name"],
                "dest_field": "",
                "dest_type": sf["type"],
            })
    return mappings


def _public(p: dict) -> dict:
    return {
        "id": p["id"],
        "name": p["name"],
        "project_id": p.get("project_id") or "",
        "source_connector_id": p.get("source_connector_id") or "",
        "dest_connector_id": p.get("dest_connector_id") or "",
        "source_config": p.get("source_config") or {},
        "dest_config": p.get("dest_config") or {},
        "field_mappings": p.get("field_mappings") or [],
        "created_at": p.get("created_at"),
        "updated_at": p.get("updated_at"),
    }
```

- [ ] **Step 3: Overwrite `app/domains/pipelines/api.py`**

```python
from fastapi import APIRouter, Request

from .controller import PipelineController

router = APIRouter()


@router.post("/api/pipelines")
async def create_pipeline(request: Request):
    return await PipelineController(request).create()


@router.get("/api/pipelines")
async def list_pipelines(request: Request):
    return await PipelineController(request).list_all()


@router.get("/api/pipelines/{pipeline_id}")
async def get_pipeline(request: Request, pipeline_id: str):
    return await PipelineController(request).get(pipeline_id)


@router.patch("/api/pipelines/{pipeline_id}")
async def update_pipeline(request: Request, pipeline_id: str):
    return await PipelineController(request).update(pipeline_id)


@router.delete("/api/pipelines/{pipeline_id}")
async def delete_pipeline(request: Request, pipeline_id: str):
    return await PipelineController(request).delete(pipeline_id)


@router.post("/api/pipelines/{pipeline_id}/discover")
async def discover_schema(request: Request, pipeline_id: str):
    return await PipelineController(request).discover(pipeline_id)


@router.post("/api/pipelines/{pipeline_id}/execute")
async def execute_pipeline(request: Request, pipeline_id: str):
    return await PipelineController(request).execute(pipeline_id)


@router.get("/api/projects/{project_id}/pipelines")
async def list_project_pipelines(request: Request, project_id: str):
    return await PipelineController(request).list_project(project_id)
```

- [ ] **Step 4: Commit**

```bash
git add ag-partic-backend/app/domains/pipelines/
git commit -m "feat: expand pipelines domain with discover and execute endpoints"
```

---

## Phase D — Runs Controller Update

### Task 6: Runs controller — generic pipeline-based sync trigger

**Files:**
- Modify: `app/domains/runs/controller.py`

- [ ] **Step 1: Add `start_pipeline_sync` method to `RunController`**

Open `app/domains/runs/controller.py`. Add this method after `execute_project_pipeline`:

```python
    async def start_pipeline_sync(self, user_id: str, pipeline: dict, sync_type: str) -> Any:
        """Trigger a Temporal SyncWorkflow for a fully-configured pipeline."""
        if sync_type not in {"full", "incremental"}:
            return error(400, "sync_type must be 'full' or 'incremental'")

        src_conn = self.repo.get_connector(user_id, pipeline["source_connector_id"])
        dst_conn = self.repo.get_connector(user_id, pipeline["dest_connector_id"])

        if src_conn.get("disconnected_at"):
            return error(400, "source connector is disconnected")
        if dst_conn.get("disconnected_at"):
            return error(400, "destination connector is disconnected")

        since_timestamp = ""
        if sync_type == "incremental":
            try:
                last = self.repo.get_last_successful_run_by_pipeline(user_id, pipeline["id"])
                if last.get("completed_at"):
                    since_timestamp = (
                        last["completed_at"].astimezone(__import__("datetime").timezone.utc)
                        .isoformat()
                        .replace("+00:00", "Z")
                    )
                else:
                    sync_type = "full"
            except NotFound:
                sync_type = "full"

        workflow_id = "sync-" + new_id()
        run = self.repo.create_pipeline_run(
            user_id,
            pipeline.get("project_id") or "",
            pipeline["id"],
            pipeline.get("environment_id") or "",
            pipeline["source_connector_id"],
            workflow_id,
            sync_type,
        )

        # Build schema from field_mappings (only mapped fields, dest_field non-empty)
        raw_mappings = pipeline.get("field_mappings") or []
        mapped = [m for m in raw_mappings if m.get("dest_field")]
        schema_fields = [
            {"Name": m["source_field"], "Type": m.get("dest_type", "string"), "Nullable": True}
            for m in mapped
        ]

        payload = {
            "RunID": run["id"],
            "SyncType": sync_type,
            "SinceTimestamp": since_timestamp,
            "Cursor": "",
            "TotalFetched": 0,
            "TotalUpserted": 0,
            "SourceConnector": {
                "Type": src_conn["type"],
                "VaultPath": src_conn["vault_path"],
                "RawConfig": src_conn.get("config") or {},
            },
            "SourceConfig": pipeline.get("source_config") or {},
            "DestConnector": {
                "Type": dst_conn["type"],
                "VaultPath": dst_conn["vault_path"],
                "RawConfig": dst_conn.get("config") or {},
            },
            "DestConfig": pipeline.get("dest_config") or {},
            "Schema": {"Fields": schema_fields},
            "FieldMappings": [
                {"SourceField": m["source_field"], "DestField": m["dest_field"], "DestType": m.get("dest_type", "string")}
                for m in mapped
            ],
        }

        cfg = get_cfg(self.request)
        try:
            temporal = await get_temporal_client(self.request)
            handle = await temporal.start_workflow(
                "SyncWorkflow",
                payload,
                id=workflow_id,
                task_queue=cfg.temporal_task_queue,
            )
            temporal_run_id = (
                getattr(handle, "result_run_id", None)
                or getattr(handle, "first_execution_run_id", None)
                or getattr(handle, "run_id", "")
                or ""
            )
        except Exception as exc:
            self.repo.mark_run_failed(run["id"], str(exc))
            return error(502, f"workflow start failed: {exc}")

        self.repo.set_run_temporal_run_id(run["id"], temporal_run_id)
        return json_response(202, {
            "run_id": run["id"],
            "status": "queued",
            "sync_type": sync_type,
            "pipeline_id": pipeline["id"],
            "workflow_id": workflow_id,
            "temporal_run_id": temporal_run_id,
        })
```

- [ ] **Step 2: Add `get_connector`, `get_last_successful_run_by_pipeline`, and `create_pipeline_run` to `RunRepo`**

Open `app/domains/runs/repo.py`. Add these methods:

```python
    def get_connector(self, user_id: str, connector_id: str) -> dict:
        return self._s.get_connector(user_id, connector_id)

    def get_last_successful_run_by_pipeline(self, user_id: str, pipeline_id: str) -> dict:
        with self._s.pool.connection() as conn:
            row = conn.execute(
                """SELECT * FROM sync_runs
                   WHERE user_id = %s AND pipeline_id = %s AND status = 'completed'
                   ORDER BY completed_at DESC LIMIT 1""",
                (user_id, pipeline_id),
            ).fetchone()
        if not row:
            from ...repositories.store import NotFound
            raise NotFound()
        return dict(row)

    def create_pipeline_run(
        self, user_id: str, project_id: str, pipeline_id: str,
        environment_id: str, connector_id: str, workflow_id: str, sync_type: str,
    ) -> dict:
        from ...tokens import new_id
        run_id = new_id()
        with self._s.pool.connection() as conn:
            conn.execute(
                """INSERT INTO sync_runs
                   (id, user_id, project_id, pipeline_id, environment_id,
                    connector_id, workflow_id, sync_type, status)
                   VALUES (%s, %s, %s, %s, %s, %s, %s, %s, 'queued')""",
                (
                    run_id, user_id,
                    project_id or None,
                    pipeline_id or None,
                    environment_id or None,
                    connector_id or None,
                    workflow_id, sync_type,
                ),
            )
        return self._s.get_run(user_id, run_id)
```

Also add `get_run` to the store if the RunRepo uses `self._s.get_run`. Open `app/domains/runs/repo.py` to confirm the pattern — the repo should delegate to the store for standard queries.

- [ ] **Step 3: Add missing imports to `app/domains/runs/controller.py`**

Make sure these imports are present at the top of the file:
```python
from ...common import (
    auth_context,
    error,
    get_cfg,
    get_store,
    get_temporal_client,
    json_body,
    json_response,
)
from ...tokens import new_id
```

- [ ] **Step 4: Commit**

```bash
git add ag-partic-backend/app/domains/runs/
git commit -m "feat: add pipeline-based sync trigger in RunController"
```

---

## Phase E — Router + Auth Middleware Update

### Task 7: Wire connectors + updated pipelines into router; update auth middleware

**Files:**
- Modify: `app/routers/api.py`
- Modify: `app/main.py`

- [ ] **Step 1: Update `app/routers/api.py`**

Replace with:
```python
from fastapi import APIRouter

from ..domains.auth.api import router as auth_router
from ..domains.connectors.api import router as connectors_router
from ..domains.connections.api import router as connections_router  # kept for backward compat
from ..domains.deployments.api import router as deployments_router
from ..domains.health.api import router as health_router
from ..domains.klaviyo.api import router as klaviyo_router
from ..domains.pipelines.api import router as pipelines_router
from ..domains.projects.api import router as projects_router
from ..domains.runs.api import router as runs_router
from ..domains.workspaces.api import router as workspaces_router


router = APIRouter()
router.include_router(health_router)
router.include_router(auth_router)
router.include_router(workspaces_router)
router.include_router(projects_router)
router.include_router(connectors_router)
router.include_router(connections_router)
router.include_router(klaviyo_router)
router.include_router(pipelines_router)
router.include_router(runs_router)
router.include_router(deployments_router)
```

- [ ] **Step 2: Update `_requires_auth` in `app/main.py`**

Add the new routes to the auth set:
```python
    auth_routes = {
        ("POST", "/api/logout"),
        ("GET", "/api/workspaces"),
        ("POST", "/api/workspaces"),
        ("POST", "/api/klaviyo/connect"),
        ("POST", "/api/klaviyo/oauth/start"),
        ("GET", "/api/connections"),
        ("POST", "/api/execute"),
        ("POST", "/api/deployments"),
        ("GET", "/api/deployments"),
        # new connector + pipeline routes
        ("POST", "/api/connectors"),
        ("GET", "/api/connectors"),
        ("POST", "/api/pipelines"),
        ("GET", "/api/pipelines"),
    }
```

And extend the prefix check:
```python
    return (
        request.url.path.startswith("/api/workspaces/")
        or request.url.path.startswith("/api/projects/")
        or request.url.path.startswith("/api/connections/")
        or request.url.path.startswith("/api/connectors/")
        or request.url.path.startswith("/api/pipelines/")
        or request.url.path.startswith("/api/runs/")
        or request.url.path.startswith("/api/deployments/")
    )
```

- [ ] **Step 3: Smoke test — start the app and check health**

```bash
cd ag-partic-backend && docker compose up -d
sleep 5
curl -s http://localhost/health | python3 -m json.tool
```
Expected: `{"status": "ok"}` or similar (no 500).

- [ ] **Step 4: Commit**

```bash
git add ag-partic-backend/app/routers/api.py ag-partic-backend/app/main.py
git commit -m "feat: wire connectors + pipelines into router and auth middleware"
```

---

## Phase F — Go: Connector Interface + Registry

### Task 8: Define connector interface and registry

**Files:**
- Create: `internal/connectors/connector.go`
- Create: `internal/connectors/registry.go`

- [ ] **Step 1: Create `internal/connectors/connector.go`**

```go
package connectors

import (
	"context"
	"encoding/json"
)

// Config is passed from Python via the Temporal workflow payload.
type Config struct {
	Type      string          `json:"Type"`
	VaultPath string          `json:"VaultPath"`
	RawConfig json.RawMessage `json:"RawConfig"` // non-secret metadata (host, port, db)
}

type SourceConfig struct {
	TableName         string `json:"table_name"`
	IncrementalColumn string `json:"incremental_column"`
}

type DestConfig struct {
	TableName string `json:"table_name"`
}

type Field struct {
	Name     string `json:"Name"`
	Type     string `json:"Type"`     // "string"|"integer"|"float"|"boolean"|"datetime"
	Nullable bool   `json:"Nullable"`
}

type Schema struct {
	Fields []Field `json:"Fields"`
}

type FieldMapping struct {
	SourceField string `json:"SourceField"`
	DestField   string `json:"DestField"`
	DestType    string `json:"DestType"`
}

type Record map[string]interface{}

type PageResult struct {
	Records    []Record `json:"Records"`
	NextCursor string   `json:"NextCursor"`
}

// Connector is implemented by each connector type (Klaviyo, MySQL).
type Connector interface {
	// Test verifies the connector credentials are valid.
	Test(ctx context.Context) error

	// DiscoverSchema returns the fields available on the source (or dest table).
	DiscoverSchema(ctx context.Context, srcCfg SourceConfig) (Schema, error)

	// CountRecords returns total matching record count (for progress reporting).
	CountRecords(ctx context.Context, srcCfg SourceConfig, since string) (int64, error)

	// ReadPage fetches one page of records from the source.
	ReadPage(ctx context.Context, srcCfg SourceConfig, cursor, since string) (PageResult, error)

	// EnsureDestSchema creates the destination table/structure if it doesn't exist.
	EnsureDestSchema(ctx context.Context, destCfg DestConfig, schema Schema, mappings []FieldMapping) error

	// WriteBatch upserts a batch of records into the destination.
	WriteBatch(ctx context.Context, destCfg DestConfig, schema Schema, mappings []FieldMapping, records []Record) (int64, error)
}
```

- [ ] **Step 2: Create `internal/connectors/registry.go`**

```go
package connectors

import (
	"fmt"

	"ag-partic-backend/internal/vaultstore"
)

// Factory creates a Connector from vault credentials and config.
type Factory func(vault *vaultstore.Store, cfg Config) Connector

var factories = map[string]Factory{}

// Register adds a connector implementation. Called from connector package init().
func Register(connType string, f Factory) {
	factories[connType] = f
}

// Get returns the Connector implementation for the given config type.
func Get(vault *vaultstore.Store, cfg Config) (Connector, error) {
	f, ok := factories[cfg.Type]
	if !ok {
		return nil, fmt.Errorf("unknown connector type %q", cfg.Type)
	}
	return f(vault, cfg), nil
}
```

- [ ] **Step 3: Verify it compiles**

```bash
cd ag-partic-backend && go build ./internal/connectors/...
```
Expected: no output (clean build).

- [ ] **Step 4: Commit**

```bash
git add ag-partic-backend/internal/connectors/
git commit -m "feat: add generic connector interface and registry"
```

---

## Phase G — Go: Klaviyo Connector Implementation

### Task 9: Klaviyo connector

**Files:**
- Create: `internal/connectors/klaviyo/klaviyo.go`

- [ ] **Step 1: Move Klaviyo OAuth helper into connector package**

The existing `internal/klaviyooauth/oauth.go` has token refresh logic. The Klaviyo connector will import it directly. No file move needed yet — just import it.

- [ ] **Step 2: Create `internal/connectors/klaviyo/klaviyo.go`**

```go
package klaviyo

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ag-partic-backend/internal/connectors"
	"ag-partic-backend/internal/klaviyooauth"
	"ag-partic-backend/internal/vaultstore"
)

const (
	base    = "https://a.klaviyo.com"
	version = "2024-10-15"
	pageSize = 100
)

func init() {
	connectors.Register("klaviyo", func(vault *vaultstore.Store, cfg connectors.Config) connectors.Connector {
		return &klaviyoConnector{vault: vault, cfg: cfg}
	})
}

type klaviyoConnector struct {
	vault *vaultstore.Store
	cfg   connectors.Config
	http  *http.Client
}

func (k *klaviyoConnector) apiKey(ctx context.Context) (string, error) {
	creds, err := k.vault.Read(k.cfg.VaultPath)
	if err != nil {
		return "", fmt.Errorf("vault read: %w", err)
	}
	if v, ok := creds["api_key"].(string); ok && v != "" {
		return v, nil
	}
	// OAuth token — refresh if needed
	accessToken, err := klaviyooauth.GetValidToken(ctx, k.vault, k.cfg.VaultPath)
	if err != nil {
		return "", fmt.Errorf("oauth token: %w", err)
	}
	return accessToken, nil
}

func (k *klaviyoConnector) client() *http.Client {
	if k.http == nil {
		k.http = &http.Client{Timeout: 60 * time.Second}
	}
	return k.http
}

func (k *klaviyoConnector) get(ctx context.Context, path string, params url.Values) (*http.Response, error) {
	apiKey, err := k.apiKey(ctx)
	if err != nil {
		return nil, err
	}
	u := base + path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Klaviyo-API-Key "+apiKey)
	req.Header.Set("revision", version)
	return k.client().Do(req)
}

func (k *klaviyoConnector) Test(ctx context.Context) error {
	params := url.Values{"page[size]": {"1"}}
	resp, err := k.get(ctx, "/api/profiles/", params)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("klaviyo test failed: %d %s", resp.StatusCode, body)
	}
	return nil
}

func (k *klaviyoConnector) DiscoverSchema(_ context.Context, _ connectors.SourceConfig) (connectors.Schema, error) {
	fields := []connectors.Field{
		{Name: "id", Type: "string", Nullable: false},
		{Name: "email", Type: "string", Nullable: true},
		{Name: "phone_number", Type: "string", Nullable: true},
		{Name: "first_name", Type: "string", Nullable: true},
		{Name: "last_name", Type: "string", Nullable: true},
		{Name: "external_id", Type: "string", Nullable: true},
		{Name: "created", Type: "datetime", Nullable: true},
		{Name: "updated", Type: "datetime", Nullable: true},
	}
	return connectors.Schema{Fields: fields}, nil
}

func (k *klaviyoConnector) CountRecords(ctx context.Context, _ connectors.SourceConfig, since string) (int64, error) {
	params := url.Values{
		"page[size]":           {"1"},
		"additional-fields[profiles]": {"predictive_analytics"},
	}
	if since != "" {
		params.Set("filter", fmt.Sprintf("greater-or-equal(updated,%s)", since))
	}
	resp, err := k.get(ctx, "/api/profiles/", params)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var body struct {
		Meta struct {
			Total *int64 `json:"total"`
		} `json:"meta"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, nil
	}
	if body.Meta.Total != nil {
		return *body.Meta.Total, nil
	}
	return 0, nil
}

func (k *klaviyoConnector) ReadPage(ctx context.Context, _ connectors.SourceConfig, cursor, since string) (connectors.PageResult, error) {
	params := url.Values{"page[size]": {strconv.Itoa(pageSize)}}
	if since != "" {
		params.Set("filter", fmt.Sprintf("greater-or-equal(updated,%s)", since))
	}
	endpoint := "/api/profiles/"
	if cursor != "" {
		endpoint = cursor // Klaviyo returns full next-page URL in links.next
	}
	resp, err := k.get(ctx, "", nil)
	if cursor != "" {
		// Use cursor URL directly
		apiKey, kerr := k.apiKey(ctx)
		if kerr != nil {
			return connectors.PageResult{}, kerr
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, cursor, nil)
		req.Header.Set("Authorization", "Klaviyo-API-Key "+apiKey)
		req.Header.Set("revision", version)
		resp, err = k.client().Do(req)
	} else {
		u := base + endpoint + "?" + params.Encode()
		apiKey, kerr := k.apiKey(ctx)
		if kerr != nil {
			return connectors.PageResult{}, kerr
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		req.Header.Set("Authorization", "Klaviyo-API-Key "+apiKey)
		req.Header.Set("revision", version)
		resp, err = k.client().Do(req)
	}
	if err != nil {
		return connectors.PageResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return connectors.PageResult{}, fmt.Errorf("KlaviyoAuth: %d", resp.StatusCode)
	}
	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return connectors.PageResult{}, fmt.Errorf("klaviyo fetch failed: %d %s", resp.StatusCode, body)
	}

	var page struct {
		Data []struct {
			ID         string `json:"id"`
			Attributes struct {
				Email       *string                `json:"email"`
				PhoneNumber *string                `json:"phone_number"`
				FirstName   *string                `json:"first_name"`
				LastName    *string                `json:"last_name"`
				ExternalID  *string                `json:"external_id"`
				Properties  map[string]interface{} `json:"properties"`
				Created     *string                `json:"created"`
				Updated     *string                `json:"updated"`
			} `json:"attributes"`
		} `json:"data"`
		Links struct {
			Next *string `json:"next"`
		} `json:"links"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
		return connectors.PageResult{}, err
	}

	records := make([]connectors.Record, 0, len(page.Data))
	for _, d := range page.Data {
		r := connectors.Record{
			"id":           d.ID,
			"email":        strVal(d.Attributes.Email),
			"phone_number": strVal(d.Attributes.PhoneNumber),
			"first_name":   strVal(d.Attributes.FirstName),
			"last_name":    strVal(d.Attributes.LastName),
			"external_id":  strVal(d.Attributes.ExternalID),
			"created":      strVal(d.Attributes.Created),
			"updated":      strVal(d.Attributes.Updated),
		}
		for k, v := range d.Attributes.Properties {
			r[k] = v
		}
		records = append(records, r)
	}

	nextCursor := ""
	if page.Links.Next != nil {
		nextCursor = *page.Links.Next
	}
	return connectors.PageResult{Records: records, NextCursor: nextCursor}, nil
}

// EnsureDestSchema is a no-op for Klaviyo (API-driven, no schema to create).
func (k *klaviyoConnector) EnsureDestSchema(_ context.Context, _ connectors.DestConfig, _ connectors.Schema, _ []connectors.FieldMapping) error {
	return nil
}

// WriteBatch upserts profiles to Klaviyo via the bulk import-jobs API.
func (k *klaviyoConnector) WriteBatch(ctx context.Context, _ connectors.DestConfig, _ connectors.Schema, mappings []connectors.FieldMapping, records []connectors.Record) (int64, error) {
	if len(records) == 0 {
		return 0, nil
	}
	apiKey, err := k.apiKey(ctx)
	if err != nil {
		return 0, err
	}
	// Build profiles payload for bulk import
	type attr struct {
		Email       interface{} `json:"email,omitempty"`
		PhoneNumber interface{} `json:"phone_number,omitempty"`
		FirstName   interface{} `json:"first_name,omitempty"`
		LastName    interface{} `json:"last_name,omitempty"`
		ExternalID  interface{} `json:"external_id,omitempty"`
		Properties  map[string]interface{} `json:"properties,omitempty"`
	}
	type profileItem struct {
		Type       string `json:"type"`
		Attributes attr   `json:"attributes"`
	}
	items := make([]profileItem, 0, len(records))
	for _, rec := range records {
		a := attr{Properties: map[string]interface{}{}}
		for _, m := range mappings {
			val := rec[m.SourceField]
			switch m.DestField {
			case "email":
				a.Email = val
			case "phone_number":
				a.PhoneNumber = val
			case "first_name":
				a.FirstName = val
			case "last_name":
				a.LastName = val
			case "external_id":
				a.ExternalID = val
			default:
				a.Properties[m.DestField] = val
			}
		}
		items = append(items, profileItem{Type: "profile", Attributes: a})
	}
	body, err := json.Marshal(map[string]interface{}{
		"data": map[string]interface{}{
			"type": "profile-bulk-import-job",
			"attributes": map[string]interface{}{
				"profiles": map[string]interface{}{"data": items},
			},
		},
	})
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		base+"/api/profile-bulk-import-jobs/",
		strings.NewReader(string(body)),
	)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Klaviyo-API-Key "+apiKey)
	req.Header.Set("revision", version)
	req.Header.Set("Content-Type", "application/json")
	resp, err := k.client().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		return 0, fmt.Errorf("klaviyo write failed: %d %s", resp.StatusCode, b)
	}
	return int64(len(records)), nil
}

func strVal(s *string) interface{} {
	if s == nil {
		return nil
	}
	return *s
}
```

- [ ] **Step 3: Check `klaviyooauth.GetValidToken` exists**

Open `internal/klaviyooauth/oauth.go` and verify `GetValidToken(ctx, vault, vaultPath)` is exported. If the function is named differently, adjust the call in `klaviyo.go`.

- [ ] **Step 4: Build to check for errors**

```bash
cd ag-partic-backend && go build ./internal/connectors/klaviyo/...
```
Expected: clean build. Fix any import or naming mismatches.

- [ ] **Step 5: Commit**

```bash
git add ag-partic-backend/internal/connectors/klaviyo/
git commit -m "feat: add Klaviyo connector implementation"
```

---

## Phase H — Go: MySQL Connector Implementation

### Task 10: MySQL connector

**Files:**
- Create: `internal/connectors/mysql/mysql.go`

- [ ] **Step 1: Create `internal/connectors/mysql/mysql.go`**

```go
package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"ag-partic-backend/internal/connectors"
	"ag-partic-backend/internal/vaultstore"
)

func init() {
	connectors.Register("mysql", func(vault *vaultstore.Store, cfg connectors.Config) connectors.Connector {
		return &mysqlConnector{vault: vault, cfg: cfg}
	})
}

var (
	dbMu  sync.Mutex
	dbMap = map[string]*sql.DB{}
)

type mysqlConnector struct {
	vault *vaultstore.Store
	cfg   connectors.Config
}

type rawCfg struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Database string `json:"database"`
}

func (m *mysqlConnector) creds(ctx context.Context) (map[string]interface{}, error) {
	return m.vault.Read(m.cfg.VaultPath)
}

func (m *mysqlConnector) db(ctx context.Context) (*sql.DB, error) {
	creds, err := m.creds(ctx)
	if err != nil {
		return nil, err
	}
	host := str(creds["host"])
	port := intVal(creds["port"], 3306)
	database := str(creds["database"])
	username := str(creds["username"])
	password := str(creds["password"])
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true&timeout=10s",
		username, password, host, port, database)
	dbMu.Lock()
	defer dbMu.Unlock()
	if existing, ok := dbMap[dsn]; ok {
		return existing, nil
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	dbMap[dsn] = db
	return db, nil
}

func (m *mysqlConnector) Test(ctx context.Context) error {
	db, err := m.db(ctx)
	if err != nil {
		return err
	}
	return db.PingContext(ctx)
}

func (m *mysqlConnector) DiscoverSchema(ctx context.Context, srcCfg connectors.SourceConfig) (connectors.Schema, error) {
	creds, err := m.creds(ctx)
	if err != nil {
		return connectors.Schema{}, err
	}
	var rc rawCfg
	if m.cfg.RawConfig != nil {
		_ = json.Unmarshal(m.cfg.RawConfig, &rc)
	}
	database := str(creds["database"])
	if rc.Database != "" {
		database = rc.Database
	}
	if srcCfg.TableName == "" {
		return connectors.Schema{}, fmt.Errorf("table_name required for mysql schema discovery")
	}
	db, err := m.db(ctx)
	if err != nil {
		return connectors.Schema{}, err
	}
	rows, err := db.QueryContext(ctx,
		`SELECT COLUMN_NAME, DATA_TYPE, IS_NULLABLE
		 FROM INFORMATION_SCHEMA.COLUMNS
		 WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
		 ORDER BY ORDINAL_POSITION`,
		database, srcCfg.TableName,
	)
	if err != nil {
		return connectors.Schema{}, err
	}
	defer rows.Close()
	var fields []connectors.Field
	for rows.Next() {
		var colName, dataType, isNullable string
		if err := rows.Scan(&colName, &dataType, &isNullable); err != nil {
			return connectors.Schema{}, err
		}
		fields = append(fields, connectors.Field{
			Name:     colName,
			Type:     mysqlTypeMap(dataType),
			Nullable: isNullable == "YES",
		})
	}
	return connectors.Schema{Fields: fields}, rows.Err()
}

func (m *mysqlConnector) CountRecords(ctx context.Context, srcCfg connectors.SourceConfig, since string) (int64, error) {
	db, err := m.db(ctx)
	if err != nil {
		return 0, err
	}
	q := fmt.Sprintf("SELECT COUNT(*) FROM `%s`", srcCfg.TableName)
	args := []interface{}{}
	if since != "" && srcCfg.IncrementalColumn != "" {
		q += fmt.Sprintf(" WHERE `%s` > ?", srcCfg.IncrementalColumn)
		args = append(args, since)
	}
	var count int64
	if err := db.QueryRowContext(ctx, q, args...).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (m *mysqlConnector) ReadPage(ctx context.Context, srcCfg connectors.SourceConfig, cursor, since string) (connectors.PageResult, error) {
	db, err := m.db(ctx)
	if err != nil {
		return connectors.PageResult{}, err
	}
	const batchSize = 500
	offset := 0
	if cursor != "" {
		fmt.Sscanf(cursor, "%d", &offset)
	}
	q := fmt.Sprintf("SELECT * FROM `%s`", srcCfg.TableName)
	args := []interface{}{}
	if since != "" && srcCfg.IncrementalColumn != "" {
		q += fmt.Sprintf(" WHERE `%s` > ?", srcCfg.IncrementalColumn)
		args = append(args, since)
	}
	q += fmt.Sprintf(" ORDER BY 1 LIMIT %d OFFSET %d", batchSize, offset)
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return connectors.PageResult{}, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return connectors.PageResult{}, err
	}
	var records []connectors.Record
	for rows.Next() {
		vals := make([]interface{}, len(cols))
		ptrs := make([]interface{}, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return connectors.PageResult{}, err
		}
		rec := connectors.Record{}
		for i, col := range cols {
			rec[col] = vals[i]
		}
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		return connectors.PageResult{}, err
	}
	nextCursor := ""
	if len(records) == batchSize {
		nextCursor = fmt.Sprintf("%d", offset+batchSize)
	}
	return connectors.PageResult{Records: records, NextCursor: nextCursor}, nil
}

func (m *mysqlConnector) EnsureDestSchema(ctx context.Context, destCfg connectors.DestConfig, schema connectors.Schema, mappings []connectors.FieldMapping) error {
	if destCfg.TableName == "" {
		return fmt.Errorf("dest_config.table_name is required")
	}
	db, err := m.db(ctx)
	if err != nil {
		return err
	}
	cols := []string{"`_id` VARCHAR(255) NOT NULL PRIMARY KEY"}
	for _, f := range schema.Fields {
		if strings.EqualFold(f.Name, "id") {
			continue // mapped to _id above
		}
		// Find dest field name from mappings
		destField := f.Name
		for _, mp := range mappings {
			if strings.EqualFold(mp.SourceField, f.Name) {
				destField = mp.DestField
				break
			}
		}
		if destField == "" {
			continue
		}
		colType := fieldTypeToSQL(f.Type)
		null := "NULL"
		if !f.Nullable {
			null = "NOT NULL DEFAULT ''"
		}
		cols = append(cols, fmt.Sprintf("`%s` %s %s", destField, colType, null))
	}
	ddl := fmt.Sprintf("CREATE TABLE IF NOT EXISTS `%s` (\n  %s\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4",
		destCfg.TableName, strings.Join(cols, ",\n  "))
	_, err = db.ExecContext(ctx, ddl)
	return err
}

func (m *mysqlConnector) WriteBatch(ctx context.Context, destCfg connectors.DestConfig, _ connectors.Schema, mappings []connectors.FieldMapping, records []connectors.Record) (int64, error) {
	if len(records) == 0 || len(mappings) == 0 {
		return 0, nil
	}
	db, err := m.db(ctx)
	if err != nil {
		return 0, err
	}
	// Build INSERT ... ON DUPLICATE KEY UPDATE
	destCols := []string{"`_id`"}
	updateParts := []string{}
	for _, mp := range mappings {
		if mp.DestField == "" {
			continue
		}
		destCols = append(destCols, fmt.Sprintf("`%s`", mp.DestField))
		updateParts = append(updateParts, fmt.Sprintf("`%s` = VALUES(`%s`)", mp.DestField, mp.DestField))
	}
	placeholders := "(" + strings.Repeat("?,", len(destCols)-1) + "?)"
	query := fmt.Sprintf(
		"INSERT INTO `%s` (%s) VALUES %s ON DUPLICATE KEY UPDATE %s",
		destCfg.TableName,
		strings.Join(destCols, ","),
		strings.Join(make([]string, len(records)), placeholders+",")[:], // will fix below
		strings.Join(updateParts, ","),
	)
	// Build properly
	rowPlaceholders := make([]string, len(records))
	for i := range rowPlaceholders {
		rowPlaceholders[i] = placeholders
	}
	query = fmt.Sprintf(
		"INSERT INTO `%s` (%s) VALUES %s ON DUPLICATE KEY UPDATE %s",
		destCfg.TableName,
		strings.Join(destCols, ","),
		strings.Join(rowPlaceholders, ","),
		strings.Join(updateParts, ","),
	)
	args := []interface{}{}
	for _, rec := range records {
		args = append(args, rec["id"]) // _id
		for _, mp := range mappings {
			if mp.DestField == "" {
				continue
			}
			args = append(args, rec[mp.SourceField])
		}
	}
	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	affected, _ := result.RowsAffected()
	return affected, nil
}

func mysqlTypeMap(dt string) string {
	switch strings.ToLower(dt) {
	case "varchar", "char", "text", "tinytext", "mediumtext", "longtext", "enum", "set":
		return "string"
	case "int", "integer", "bigint", "smallint", "mediumint", "tinyint":
		return "integer"
	case "float", "double", "decimal", "numeric", "real":
		return "float"
	case "datetime", "timestamp", "date":
		return "datetime"
	case "bit":
		return "boolean"
	default:
		return "string"
	}
}

func fieldTypeToSQL(t string) string {
	switch t {
	case "integer":
		return "BIGINT"
	case "float":
		return "DOUBLE"
	case "boolean":
		return "TINYINT(1)"
	case "datetime":
		return "DATETIME"
	default:
		return "TEXT"
	}
}

func str(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func intVal(v interface{}, def int) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return def
}
```

- [ ] **Step 2: Build to check for errors**

```bash
cd ag-partic-backend && go build ./internal/connectors/mysql/...
```
Fix any import or type errors.

- [ ] **Step 3: Commit**

```bash
git add ag-partic-backend/internal/connectors/mysql/
git commit -m "feat: add MySQL connector implementation"
```

---

## Phase I — Go: Generic Activities + SyncWorkflow

### Task 11: Generic connector activities

**Files:**
- Create: `internal/activities/connector_activities.go`
- Modify: `internal/activities/activities.go`

- [ ] **Step 1: Create `internal/activities/connector_activities.go`**

```go
package activities

import (
	"context"

	"ag-partic-backend/internal/connectors"
)

// TestConnector verifies that a connector's credentials are valid.
func (a *Activities) TestConnector(ctx context.Context, cfg connectors.Config) error {
	conn, err := connectors.Get(a.secrets, cfg)
	if err != nil {
		return err
	}
	return conn.Test(ctx)
}

// DiscoverSchema returns the field list for a source connector.
func (a *Activities) DiscoverSchema(ctx context.Context, cfg connectors.Config, srcCfg connectors.SourceConfig) (connectors.Schema, error) {
	conn, err := connectors.Get(a.secrets, cfg)
	if err != nil {
		return connectors.Schema{}, err
	}
	return conn.DiscoverSchema(ctx, srcCfg)
}

// CountSourceRecords returns the total matching record count from the source.
func (a *Activities) CountSourceRecords(ctx context.Context, cfg connectors.Config, srcCfg connectors.SourceConfig, since string) (int64, error) {
	conn, err := connectors.Get(a.secrets, cfg)
	if err != nil {
		return 0, err
	}
	return conn.CountRecords(ctx, srcCfg, since)
}

// ReadSourcePage fetches one page of records from the source.
func (a *Activities) ReadSourcePage(ctx context.Context, cfg connectors.Config, srcCfg connectors.SourceConfig, cursor, since string) (connectors.PageResult, error) {
	conn, err := connectors.Get(a.secrets, cfg)
	if err != nil {
		return connectors.PageResult{}, err
	}
	return conn.ReadPage(ctx, srcCfg, cursor, since)
}

// EnsureDestSchema creates the destination table/structure if it doesn't exist.
func (a *Activities) EnsureDestSchema(ctx context.Context, cfg connectors.Config, destCfg connectors.DestConfig, schema connectors.Schema, mappings []connectors.FieldMapping) error {
	conn, err := connectors.Get(a.secrets, cfg)
	if err != nil {
		return err
	}
	return conn.EnsureDestSchema(ctx, destCfg, schema, mappings)
}

// WriteDestBatch upserts a batch of records into the destination.
func (a *Activities) WriteDestBatch(ctx context.Context, cfg connectors.Config, destCfg connectors.DestConfig, schema connectors.Schema, mappings []connectors.FieldMapping, records []connectors.Record) (int64, error) {
	conn, err := connectors.Get(a.secrets, cfg)
	if err != nil {
		return 0, err
	}
	return conn.WriteBatch(ctx, destCfg, schema, mappings, records)
}
```

- [ ] **Step 2: Build to verify**

```bash
cd ag-partic-backend && go build ./internal/activities/...
```

- [ ] **Step 3: Commit**

```bash
git add ag-partic-backend/internal/activities/connector_activities.go
git commit -m "feat: add generic connector activities"
```

---

### Task 12: SyncWorkflow (generic, replaces KlaviyoSyncWorkflow)

**Files:**
- Create: `internal/workflows/sync.go`

- [ ] **Step 1: Create `internal/workflows/sync.go`**

```go
package workflows

import (
	"time"

	"ag-partic-backend/internal/activities"
	"ag-partic-backend/internal/connectors"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const syncContinueAsNewHistorySize = 20_000_000

type SyncRequest struct {
	RunID          string `json:"RunID"`
	SyncType       string `json:"SyncType"`
	SinceTimestamp string `json:"SinceTimestamp"`
	Cursor         string `json:"Cursor"`
	TotalFetched   int64  `json:"TotalFetched"`
	TotalUpserted  int64  `json:"TotalUpserted"`

	SourceConnector connectors.Config       `json:"SourceConnector"`
	SourceConfig    connectors.SourceConfig `json:"SourceConfig"`
	DestConnector   connectors.Config       `json:"DestConnector"`
	DestConfig      connectors.DestConfig   `json:"DestConfig"`
	Schema          connectors.Schema       `json:"Schema"`
	FieldMappings   []connectors.FieldMapping `json:"FieldMappings"`
}

type SyncResult struct {
	TotalFetched  int64 `json:"TotalFetched"`
	TotalUpserted int64 `json:"TotalUpserted"`
}

func SyncWorkflow(ctx workflow.Context, req SyncRequest) (SyncResult, error) {
	opts := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		HeartbeatTimeout:    30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:        time.Second,
			BackoffCoefficient:     2,
			MaximumInterval:        30 * time.Second,
			MaximumAttempts:        5,
			NonRetryableErrorTypes: []string{"KlaviyoAuth", "KlaviyoBadRequest"},
		},
	}
	ctx = workflow.WithActivityOptions(ctx, opts)

	result := SyncResult{
		TotalFetched:  req.TotalFetched,
		TotalUpserted: req.TotalUpserted,
	}

	if req.Cursor == "" {
		// First execution — setup
		if err := workflow.ExecuteActivity(ctx, "MarkRunStarted", req.RunID).Get(ctx, nil); err != nil {
			return result, err
		}
		if err := workflow.ExecuteActivity(ctx, "EnsureDestSchema",
			req.DestConnector, req.DestConfig, req.Schema, req.FieldMappings,
		).Get(ctx, nil); err != nil {
			_ = workflow.ExecuteActivity(ctx, "MarkRunFailed", req.RunID, err.Error()).Get(ctx, nil)
			return result, err
		}
		var total int64
		_ = workflow.ExecuteActivity(ctx, "CountSourceRecords",
			req.SourceConnector, req.SourceConfig, req.SinceTimestamp,
		).Get(ctx, &total)
		if total > 0 {
			_ = workflow.ExecuteActivity(ctx, "SetRunKlaviyoTotal", req.RunID, total).Get(ctx, nil)
		}
	}

	cursor := req.Cursor
	var pendingWrite workflow.Future

	drainWrite := func() error {
		if pendingWrite == nil {
			return nil
		}
		var upserted int64
		if err := pendingWrite.Get(ctx, &upserted); err != nil {
			return err
		}
		result.TotalUpserted += upserted
		pendingWrite = nil
		return nil
	}

	for {
		if workflow.GetInfo(ctx).GetCurrentHistorySize() >= syncContinueAsNewHistorySize {
			if err := drainWrite(); err != nil {
				_ = workflow.ExecuteActivity(ctx, "MarkRunFailed", req.RunID, err.Error()).Get(ctx, nil)
				return result, err
			}
			return result, workflow.NewContinueAsNewError(ctx, SyncWorkflow, SyncRequest{
				RunID:           req.RunID,
				SyncType:        req.SyncType,
				SinceTimestamp:  req.SinceTimestamp,
				Cursor:          cursor,
				TotalFetched:    result.TotalFetched,
				TotalUpserted:   result.TotalUpserted,
				SourceConnector: req.SourceConnector,
				SourceConfig:    req.SourceConfig,
				DestConnector:   req.DestConnector,
				DestConfig:      req.DestConfig,
				Schema:          req.Schema,
				FieldMappings:   req.FieldMappings,
			})
		}

		fetchFuture := workflow.ExecuteActivity(ctx, "ReadSourcePage",
			req.SourceConnector, req.SourceConfig, cursor, req.SinceTimestamp,
		)

		if err := drainWrite(); err != nil {
			_ = workflow.ExecuteActivity(ctx, "MarkRunFailed", req.RunID, err.Error()).Get(ctx, nil)
			return result, err
		}

		_ = workflow.ExecuteActivity(ctx, "UpdateRunProgress", req.RunID, result.TotalFetched, result.TotalUpserted).Get(ctx, nil)

		var page connectors.PageResult
		if err := fetchFuture.Get(ctx, &page); err != nil {
			_ = drainWrite()
			_ = workflow.ExecuteActivity(ctx, "MarkRunFailed", req.RunID, err.Error()).Get(ctx, nil)
			return result, err
		}
		result.TotalFetched += int64(len(page.Records))

		if len(page.Records) > 0 {
			pendingWrite = workflow.ExecuteActivity(ctx, "WriteDestBatch",
				req.DestConnector, req.DestConfig, req.Schema, req.FieldMappings, page.Records,
			)
		}

		if page.NextCursor == "" {
			if err := drainWrite(); err != nil {
				_ = workflow.ExecuteActivity(ctx, "MarkRunFailed", req.RunID, err.Error()).Get(ctx, nil)
				return result, err
			}
			break
		}
		cursor = page.NextCursor
	}

	if err := workflow.ExecuteActivity(ctx, "MarkRunCompleted",
		req.RunID, result.TotalFetched, result.TotalUpserted,
	).Get(ctx, nil); err != nil {
		return result, err
	}
	return result, nil
}
```

- [ ] **Step 2: Build to verify**

```bash
cd ag-partic-backend && go build ./internal/workflows/...
```

- [ ] **Step 3: Commit**

```bash
git add ag-partic-backend/internal/workflows/sync.go
git commit -m "feat: add generic SyncWorkflow replacing KlaviyoSyncWorkflow"
```

---

## Phase J — Go: Worker Registration Update

### Task 13: Update `cmd/worker/main.go` + remove old files

**Files:**
- Modify: `cmd/worker/main.go`
- Delete: `internal/workflows/klaviyo_sync.go`
- Delete: `internal/activities/klaviyo.go`
- Delete: `internal/activities/mysql.go`
- Delete: `internal/activities/connections.go`
- Delete: `internal/activities/types.go`

- [ ] **Step 1: Read current `cmd/worker/main.go`**

Read the file to see current activity/workflow registrations.

- [ ] **Step 2: Rewrite `cmd/worker/main.go`**

Replace the workflow and activity registrations. The file must:
- Import the connector packages (to trigger their `init()` registrations)
- Register `SyncWorkflow` (not `KlaviyoSyncWorkflow`)
- Register all new generic activities
- Keep `MarkRunStarted`, `MarkRunCompleted`, `MarkRunFailed`, `UpdateRunProgress`, `SetRunKlaviyoTotal` from `run_status.go`

```go
package main

import (
	"log"

	"ag-partic-backend/internal/activities"
	"ag-partic-backend/internal/config"
	"ag-partic-backend/internal/vaultstore"
	"ag-partic-backend/internal/workflows"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	// Import connector packages to trigger init() registration
	_ "ag-partic-backend/internal/connectors/klaviyo"
	_ "ag-partic-backend/internal/connectors/mysql"
)

func main() {
	cfg := config.Load()

	c, err := client.Dial(client.Options{
		HostPort:  cfg.TemporalAddress,
		Namespace: cfg.TemporalNamespace,
	})
	if err != nil {
		log.Fatalf("temporal dial: %v", err)
	}
	defer c.Close()

	secrets := vaultstore.New(cfg.VaultAddr, cfg.VaultToken)
	acts := activities.New(cfg, secrets)

	w := worker.New(c, cfg.TemporalTaskQueue, worker.Options{})

	// Workflow
	w.RegisterWorkflow(workflows.SyncWorkflow)

	// Generic connector activities
	w.RegisterActivity(acts.TestConnector)
	w.RegisterActivity(acts.DiscoverSchema)
	w.RegisterActivity(acts.CountSourceRecords)
	w.RegisterActivity(acts.ReadSourcePage)
	w.RegisterActivity(acts.EnsureDestSchema)
	w.RegisterActivity(acts.WriteDestBatch)

	// Run status callbacks (unchanged)
	w.RegisterActivity(acts.MarkRunStarted)
	w.RegisterActivity(acts.MarkRunCompleted)
	w.RegisterActivity(acts.MarkRunFailed)
	w.RegisterActivity(acts.UpdateRunProgress)
	w.RegisterActivity(acts.SetRunKlaviyoTotal)

	if err := w.Run(worker.InterruptCh()); err != nil {
		log.Fatalf("worker: %v", err)
	}
}
```

> **Note:** Check `config.Load()` vs the existing config load function name in `internal/config/config.go` — it may be `MustLoad()` or similar. Match the existing call pattern.

- [ ] **Step 3: Full build check**

```bash
cd ag-partic-backend && go build ./...
```
Expected: clean build. Fix any import errors.

- [ ] **Step 4: Remove old files (after confirming build is clean)**

```bash
rm ag-partic-backend/internal/workflows/klaviyo_sync.go
rm ag-partic-backend/internal/activities/klaviyo.go
rm ag-partic-backend/internal/activities/mysql.go
rm ag-partic-backend/internal/activities/connections.go
rm ag-partic-backend/internal/activities/types.go
```

- [ ] **Step 5: Build again after deletion**

```bash
cd ag-partic-backend && go build ./...
```
Expected: clean. If any compilation errors appear, the deleted files had code still referenced elsewhere — investigate and fix.

- [ ] **Step 6: Commit**

```bash
git add -A ag-partic-backend/cmd/ ag-partic-backend/internal/
git commit -m "feat: update worker to register SyncWorkflow + generic activities; remove old fixed workflow files"
```

---

## Phase K — Integration Smoke Test

### Task 14: End-to-end smoke test

- [ ] **Step 1: Start the full stack**

```bash
cd ag-partic-backend && docker compose up -d
sleep 10
```

- [ ] **Step 2: Verify migration and health**

```bash
curl -s http://localhost/health
```
Expected: `{"status":"ok"}` (or equivalent).

- [ ] **Step 3: Register a user and get a token**

```bash
TOKEN=$(curl -s -X POST http://localhost/api/register \
  -H "Content-Type: application/json" \
  -d '{"username":"demo","password":"demo1234"}' | python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")
echo "Token: $TOKEN"
```

- [ ] **Step 4: Create a Klaviyo connector**

```bash
curl -s -X POST http://localhost/api/connectors \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Test Klaviyo",
    "type": "klaviyo",
    "credentials": {"api_key": "pk_test_xxx"}
  }' | python3 -m json.tool
```
Expected: `201` response with connector `id`, `type: "klaviyo"`.

- [ ] **Step 5: Test the connector**

```bash
CONN_ID=<id from above>
curl -s -X POST http://localhost/api/connectors/$CONN_ID/test \
  -H "Authorization: Bearer $TOKEN" | python3 -m json.tool
```
Expected: `{"ok": true}` or `{"ok": false, "error": "..."}` (not a 500).

- [ ] **Step 6: Create a MySQL connector**

```bash
curl -s -X POST http://localhost/api/connectors \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Local MySQL",
    "type": "mysql",
    "credentials": {
      "host": "mysql",
      "port": 3306,
      "database": "testdb",
      "username": "root",
      "password": "rootpass"
    }
  }' | python3 -m json.tool
```
Expected: `201` with `type: "mysql"`, `host`, `database` in response.

- [ ] **Step 7: Create a pipeline**

```bash
KLAVIYO_ID=<klaviyo connector id>
MYSQL_ID=<mysql connector id>
curl -s -X POST http://localhost/api/pipelines \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d "{
    \"name\": \"Klaviyo to MySQL\",
    \"source_connector_id\": \"$KLAVIYO_ID\",
    \"dest_connector_id\": \"$MYSQL_ID\",
    \"dest_config\": {\"table_name\": \"klaviyo_profiles\"},
    \"field_mappings\": [
      {\"source_field\": \"id\", \"dest_field\": \"id\", \"dest_type\": \"string\"},
      {\"source_field\": \"email\", \"dest_field\": \"email\", \"dest_type\": \"string\"}
    ]
  }" | python3 -m json.tool
```
Expected: `201` with full pipeline object.

- [ ] **Step 8: Run schema discovery**

```bash
PIPELINE_ID=<pipeline id>
curl -s -X POST http://localhost/api/pipelines/$PIPELINE_ID/discover \
  -H "Authorization: Bearer $TOKEN" | python3 -m json.tool
```
Expected: `source_fields`, `dest_fields`, `proposed_mappings` in response.

- [ ] **Step 9: Verify Go worker connects to Temporal**

```bash
docker compose logs worker | tail -20
```
Expected: no crash, worker polling message like `"Started processing"` or similar.

- [ ] **Step 10: Final commit**

```bash
git add -A ag-partic-backend/
git commit -m "chore: integration smoke test complete — generic connector pipeline refactor done"
```

---

## Appendix: Key Type Contract (Python → Go)

The Temporal payload Python sends for `SyncWorkflow` must match exactly:

```json
{
  "RunID": "run_xxx",
  "SyncType": "full",
  "SinceTimestamp": "",
  "Cursor": "",
  "TotalFetched": 0,
  "TotalUpserted": 0,
  "SourceConnector": {
    "Type": "klaviyo",
    "VaultPath": "secret/connectors/user_xxx/conn_yyy",
    "RawConfig": {}
  },
  "SourceConfig": { "table_name": "", "incremental_column": "" },
  "DestConnector": {
    "Type": "mysql",
    "VaultPath": "secret/connectors/user_xxx/conn_zzz",
    "RawConfig": { "host": "...", "port": 3306, "database": "..." }
  },
  "DestConfig": { "table_name": "klaviyo_profiles" },
  "Schema": {
    "Fields": [
      { "Name": "id", "Type": "string", "Nullable": false },
      { "Name": "email", "Type": "string", "Nullable": true }
    ]
  },
  "FieldMappings": [
    { "SourceField": "id", "DestField": "id", "DestType": "string" },
    { "SourceField": "email", "DestField": "email", "DestType": "string" }
  ]
}
```

JSON field names are **PascalCase** for Go compatibility (Temporal serializes to JSON using Go struct tags).
