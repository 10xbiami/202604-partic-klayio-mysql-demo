# Frontend Handoff

Use [openapi.yaml](openapi.yaml) as the Swagger/OpenAPI source.

Base URL:

```text
http://127.0.0.1:8080
```

Auth:

```text
Authorization: Bearer <token from POST /api/login>
```

## Primary User Journey

1. `POST /api/users` - create account.
2. `POST /api/login` - get `token` and `expires_at`.
3. `GET /api/workspaces` - list the user's workspaces.
4. `POST /api/workspaces` - create a workspace.
5. `GET /api/workspaces/{workspace_id}/projects` - list projects in one workspace.
6. `POST /api/workspaces/{workspace_id}/projects` - create a project. The backend also creates the default `Klaviyo Profile Sync` pipeline for that project.
7. `GET /api/projects/{project_id}/pipelines` - list the project pipelines. Pipeline creation is not implemented in this phase.
8. `POST /api/projects/{project_id}/environments` - create environments such as `testing`, `production`, or any custom name.
9. Add credentials to an environment:
   - Private key: `POST /api/projects/{project_id}/environments/{environment_id}/klaviyo/connect`
   - OAuth: `POST /api/projects/{project_id}/environments/{environment_id}/klaviyo/oauth/start`
10. Publish the pipeline to an environment: `POST /api/projects/{project_id}/pipelines/{pipeline_id}/deployments`.
11. Execute a deployed pipeline version from the website: `POST /api/projects/{project_id}/pipelines/{pipeline_id}/execute`.
12. External systems trigger with `POST /api/public/trigger` and `X-API-Key`.
13. Read history at project, environment, credential, or deployment level.

Legacy user-level endpoints (`/api/connections`, `/api/execute`, `/api/deployments`) remain available, but new UI should use the project/environment endpoints.

## Hierarchy

```text
user
  workspace
    project
      pipeline: Klaviyo Profile Sync
      environments: testing, production, ...
        connection credentials: Klaviyo + MySQL, stored in Vault
        deployments: pipeline versions published to this environment
        runs/logs: scoped to this environment
```

Each project has its own pipeline instance. For now that pipeline is always the existing Klaviyo-to-MySQL sync. Future pipeline types can be added as more rows in `pipelines`.

## Workspace And Project Setup

```http
POST /api/workspaces
Authorization: Bearer <token>
Content-Type: application/json

{ "name": "Acme" }
```

```http
POST /api/workspaces/{workspace_id}/projects
Authorization: Bearer <token>
Content-Type: application/json

{ "name": "Website CRM Sync" }
```

Response:

```json
{
  "project": {
    "id": "project_id",
    "workspace_id": "workspace_id",
    "owner_user_id": "user_id",
    "name": "Website CRM Sync",
    "created_at": "2026-04-29T10:00:00Z"
  },
  "default_pipeline": {
    "id": "pipeline_id",
    "project_id": "project_id",
    "owner_user_id": "user_id",
    "name": "Klaviyo Profile Sync",
    "kind": "klaviyo_profile_sync",
    "created_at": "2026-04-29T10:00:00Z"
  }
}
```

## Environments

```http
POST /api/projects/{project_id}/environments
Authorization: Bearer <token>
Content-Type: application/json

{ "name": "testing" }
```

List environments:

```http
GET /api/projects/{project_id}/environments
Authorization: Bearer <token>
```

## Pipelines

```http
GET /api/projects/{project_id}/pipelines
Authorization: Bearer <token>
```

The only pipeline available right now is the default `Klaviyo Profile Sync` created with the project. Do not build a create-pipeline UI yet.

## Environment Credentials

Create a Klaviyo private-key connection for one environment:

```http
POST /api/projects/{project_id}/environments/{environment_id}/klaviyo/connect
Authorization: Bearer <token>
Content-Type: application/json

{
  "name": "testing-mysql",
  "klaviyo_api_key": "pk_live_or_private_key_here",
  "mysql": {
    "host": "mysql",
    "port": 3306,
    "database": "klaviyo_test",
    "username": "klaviyo_user",
    "password": "klaviyo_password"
  }
}
```

The private-key response uses `connection_id` for the created credential id.

List credentials for one environment:

```http
GET /api/projects/{project_id}/environments/{environment_id}/connections
Authorization: Bearer <token>
```

Each item includes `status`, `disconnected_at`, and `deployment_versions`. Use `deployment_versions` to show which pipeline versions are bound to that credential.

Disconnect a credential:

```http
DELETE /api/projects/{project_id}/environments/{environment_id}/connections/{connection_id}
Authorization: Bearer <token>
```

Reconnect or update a credential:

```http
PATCH /api/projects/{project_id}/environments/{environment_id}/connections/{connection_id}
Authorization: Bearer <token>
Content-Type: application/json

{
  "name": "testing-mysql-reconnected",
  "klaviyo_api_key": "new_private_key_when_api_key_auth",
  "mysql": {
    "host": "mysql",
    "port": 3306,
    "database": "klaviyo_test",
    "username": "klaviyo_user",
    "password": "klaviyo_password"
  }
}
```

An environment can have multiple credentials. When publishing a deployment, omit `connection_id` only if the environment has exactly one connected credential. If it has more than one, the backend returns `400` and requires `connection_id`.

## Execute Pipeline

The pipeline does not run directly against an environment credential. It must first be published as a deployment version for that environment.

```http
POST /api/projects/{project_id}/pipelines/{pipeline_id}/execute
Authorization: Bearer <token>
Content-Type: application/json

{
  "environment_id": "environment_id",
  "deployment_id": "deployment_id",
  "sync_type": "incremental"
}
```

If only one deployment version exists for that pipeline/environment, `deployment_id` can be omitted. If multiple versions exist, the backend returns `400` and requires `deployment_id`.

`sync_type` can be `full` or `incremental`. Incremental falls back to full when there is no prior completed run for the selected deployment credential.

## Logs And History

```http
GET /api/projects/{project_id}/runs
Authorization: Bearer <token>
```

```http
GET /api/projects/{project_id}/environments/{environment_id}/runs
Authorization: Bearer <token>
```

```http
GET /api/projects/{project_id}/runs/{run_id}
Authorization: Bearer <token>
```

Runs include `project_id`, `pipeline_id`, `environment_id`, `connection_id`, `deployment_id`, `status`, `error_message`, progress counts, and timestamps. Users only receive runs belonging to their own project membership.

## Deployments

Publish the pipeline to an environment:

```http
POST /api/projects/{project_id}/pipelines/{pipeline_id}/deployments
Authorization: Bearer <token>
Content-Type: application/json

{
  "name": "prod-webhook",
  "environment_id": "production_environment_id",
  "connection_id": "optional_when_only_one_env_credential"
}
```

Response includes `version` and `api_key`. The `api_key` is shown once; store it client-side because it is not returned again.

List and inspect deployments:

```http
GET /api/projects/{project_id}/deployments
GET /api/projects/{project_id}/environments/{environment_id}/deployments
GET /api/projects/{project_id}/deployments/{deployment_id}
GET /api/projects/{project_id}/deployments/{deployment_id}/runs
DELETE /api/projects/{project_id}/deployments/{deployment_id}
```

Every publish creates a new version for that pipeline/environment. Old versions remain runnable with their own API key and bound credential until deleted.

## Public Trigger

```http
POST /api/public/trigger
X-API-Key: <deployment api_key>
Content-Type: application/json

{ "sync_type": "incremental" }
```

The deployment key determines the project, pipeline, environment, and connection. Runs triggered this way appear in the same project logs.

## OAuth Redirect URL

Allowlist this URL in the Klaviyo app:

```text
http://localhost:8080/api/klaviyo/oauth/callback
```

Start OAuth from the environment-scoped endpoint. The callback stores tokens in Vault and redirects to `frontend_redirect_url` with:

```text
?status=connected&connection_id=<id>&project_id=<id>&environment_id=<id>&auth_type=oauth&name=<name>
```

On failure:

```text
?status=failed&error=<message>
```
