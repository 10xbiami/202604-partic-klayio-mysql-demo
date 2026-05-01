# Klaviyo to MySQL Temporal Prototype

Prototype stack:

- `apisix` public router on `http://127.0.0.1:8080`
- Python FastAPI service for auth, workspaces, projects, pipelines, connections, deployments, and workflow execution
- Go Temporal worker for Klaviyo profile sync
- PostgreSQL master DB for users, sessions, connections, and run metadata
- Vault for user-supplied Klaviyo/MySQL credentials
- MySQL test target for synced profile rows

## Run

```bash
cp .env.example .env
docker compose up -d --build
curl http://127.0.0.1:8080/health
```

Temporal UI is routed through APISIX at `http://127.0.0.1:8080/temporal/`.

## API Flow

Swagger/OpenAPI handoff for frontend lives at `docs/openapi.yaml`; see `docs/frontend-handoff.md` for the short integration flow.

Create user:

```bash
curl -X POST http://127.0.0.1:8080/api/users \
  -H 'Content-Type: application/json' \
  -d '{"username":"demo_user","password":"demo_password"}'
```

Login:

```bash
curl -X POST http://127.0.0.1:8080/api/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"demo_user","password":"demo_password"}'
```

Create a workspace. A user only sees workspaces where they are a member:

```bash
curl -X POST http://127.0.0.1:8080/api/workspaces \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <token>' \
  -d '{"name":"Demo Workspace"}'
```

Create a project in the workspace. Every new project automatically receives the current built-in pipeline instance, `Klaviyo Profile Sync`:

```bash
curl -X POST http://127.0.0.1:8080/api/workspaces/<workspace_id>/projects \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <token>' \
  -d '{"name":"Demo Project"}'
```

List project pipelines. Pipeline creation is not implemented yet; the UI should only show the default pipeline for now:

```bash
curl http://127.0.0.1:8080/api/projects/<project_id>/pipelines \
  -H 'Authorization: Bearer <token>'
```

Create as many environments as the project needs:

```bash
curl -X POST http://127.0.0.1:8080/api/projects/<project_id>/environments \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <token>' \
  -d '{"name":"testing"}'
```

Connect Klaviyo and a MySQL target to an environment with a private API key. These credentials are supplied by the user, stored in Vault, and scoped to the environment:

```bash
curl -X POST http://127.0.0.1:8080/api/projects/<project_id>/environments/<environment_id>/klaviyo/connect \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <token>' \
  -d '{
    "name": "local-mysql-test",
    "klaviyo_api_key": "<private-klaviyo-api-key>",
    "mysql": {
      "host": "mysql",
      "port": 3306,
      "database": "klaviyo_test",
      "username": "klaviyo_user",
      "password": "klaviyo_password"
    }
  }'
```

Or start Klaviyo OAuth. Allowlist this redirect URL in the Klaviyo app:

```text
http://localhost:8080/api/klaviyo/oauth/callback
```

```bash
curl -X POST http://127.0.0.1:8080/api/projects/<project_id>/environments/<environment_id>/klaviyo/oauth/start \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <token>' \
  -d '{
    "name": "local-oauth-test",
    "scope": "accounts:read profiles:read",
    "frontend_redirect_url": "http://localhost:5173/integrations/klaviyo/callback",
    "mysql": {
      "host": "mysql",
      "port": 3306,
      "database": "klaviyo_test",
      "username": "klaviyo_user",
      "password": "klaviyo_password"
    }
  }'
```

Open the returned `authorization_url` in the browser. Klaviyo redirects back to `/api/klaviyo/oauth/callback`, where the backend exchanges the code, stores OAuth tokens in Vault, then redirects to `frontend_redirect_url` when it is supplied.

List credentials in an environment. The response includes connection status and the deployment versions that use each credential:

```bash
curl http://127.0.0.1:8080/api/projects/<project_id>/environments/<environment_id>/connections \
  -H 'Authorization: Bearer <token>'
```

Disconnect or reconnect an environment credential:

```bash
curl -X DELETE http://127.0.0.1:8080/api/projects/<project_id>/environments/<environment_id>/connections/<connection_id> \
  -H 'Authorization: Bearer <token>'

curl -X PATCH http://127.0.0.1:8080/api/projects/<project_id>/environments/<environment_id>/connections/<connection_id> \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <token>' \
  -d '{"name":"local-mysql-test-reconnected"}'
```

Publish the pipeline to an environment before running it. Each publish creates a deployment version for that pipeline/environment and binds that version to one environment credential. If the environment has one connected credential, `connection_id` can be omitted. If it has multiple connected credentials, send the intended `connection_id`:

```bash
curl -X POST http://127.0.0.1:8080/api/projects/<project_id>/pipelines/<pipeline_id>/deployments \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <token>' \
  -d '{"name":"testing-v1","environment_id":"<environment_id>","connection_id":"<connection_id>"}'
```

Run a deployed version from the website. If only one deployment exists for the pipeline/environment, `deployment_id` can be omitted. If multiple versions exist, send `deployment_id`:

```bash
curl -X POST http://127.0.0.1:8080/api/projects/<project_id>/pipelines/<pipeline_id>/execute \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <token>' \
  -d '{"environment_id":"<environment_id>","deployment_id":"<deployment_id>","sync_type":"incremental"}'
```

Run the same deployment from outside the app with its API key:

```bash
curl -X POST http://127.0.0.1:8080/api/public/trigger \
  -H 'Content-Type: application/json' \
  -H 'X-API-Key: <deployment_api_key>' \
  -d '{"sync_type":"incremental"}'
```

Check project-scoped or environment-scoped runs:

```bash
curl http://127.0.0.1:8080/api/projects/<project_id>/runs/<run_id> \
  -H 'Authorization: Bearer <token>'

curl http://127.0.0.1:8080/api/projects/<project_id>/environments/<environment_id>/runs \
  -H 'Authorization: Bearer <token>'
```

List deployment versions for one environment:

```bash
curl http://127.0.0.1:8080/api/projects/<project_id>/environments/<environment_id>/deployments \
  -H 'Authorization: Bearer <token>'
```

Logout:

```bash
curl -X POST http://127.0.0.1:8080/api/logout \
  -H 'Authorization: Bearer <token>'
```

## Notes

Vault runs in dev mode for this prototype. The app stores connection secrets under `secret/data/connections/<user_id>/<connection_id>`. The master PostgreSQL database owns the hierarchy and records which workspace, project, environment, pipeline, deployment, and run each connection belongs to. Move Vault to file or raft storage with a restricted app token before treating this as production infrastructure.

Legacy endpoints such as `/api/klaviyo/connect`, `/api/execute`, and `/api/deployments` are still present for compatibility, but new frontend work should use the project/environment-scoped endpoints above.
