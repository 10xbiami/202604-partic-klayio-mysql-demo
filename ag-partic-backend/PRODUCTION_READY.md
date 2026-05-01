# Production Readiness Review

This system is not production-ready yet. The new workspace/project/environment hierarchy gives the backend a better ownership model, but the current Docker/Vault/security posture is still prototype-grade.

Use this document as the hardening checklist before exposing the service to real customer data or production Klaviyo/MySQL credentials.

## Current Security Status

### What Is Reasonably Protected Now

- Passwords are hashed with bcrypt before storage.
- Session tokens are random opaque tokens and only token hashes are stored in PostgreSQL.
- New project-scoped endpoints check workspace membership before returning projects, pipelines, environments, project runs, and deployments.
- Pipeline execution checks that:
  - the authenticated user can access the pipeline,
  - the pipeline belongs to the requested project,
  - the environment belongs to the requested project,
  - the selected connection belongs to the authenticated user and environment.
- Project run endpoints only return runs for the current user and requested project.
- Deployment API keys are generated as random tokens and only hashes are stored in PostgreSQL.
- Klaviyo/MySQL credential values are not returned by API responses after being stored.

### What Is Not Production-Safe

- Vault is running in dev mode.
- API and worker use the Vault root/dev token.
- Vault is reached over HTTP inside Docker.
- There is no Vault policy separation between API and worker.
- There is no real workspace invite or role-based permission model.
- Deployment API keys do not expire and are not rate-limited.
- Temporal UI is exposed through APISIX without authentication.
- PostgreSQL, MySQL, Vault, and Temporal ports are exposed on localhost for development.
- The local `.env` contains a real-looking Klaviyo OAuth client secret. Rotate it before production.

## Critical Blockers

### 1. Replace Vault Dev Mode

Current Docker config uses:

```yaml
command: server -dev
VAULT_DEV_ROOT_TOKEN_ID: ...
```

This is only acceptable for local development.

Required production changes:

- Run Vault with file, raft, or managed storage.
- Enable TLS.
- Remove `VAULT_DEV_ROOT_TOKEN_ID`.
- Do not store or inject root tokens into API or worker containers.
- Enable Vault audit logs.
- Define operational unseal/recovery process.
- Back up Vault storage and test restores.

### 2. Split Vault Policies

The process does not currently have read-only access to Vault. API and worker both receive the same token, and it is effectively root in dev mode.

Required policies:

- API token:
  - create/update connection secrets under the allowed app prefix,
  - read only when needed for credential updates,
  - no list access unless explicitly required,
  - no admin/system capabilities.
- Worker token:
  - read connection secrets for workflow execution,
  - update OAuth token fields if refresh is required,
  - no ability to create unrelated secrets,
  - no list/admin/system capabilities.

Preferred long-term model:

- Store secrets under workspace/project/environment-aware paths, not only `connections/<user_id>/<connection_id>`.
- Use Vault AppRole, Kubernetes auth, or another machine-auth method instead of static tokens in `.env`.
- Rotate service tokens automatically.

### 3. Rotate Exposed Secrets

The local `.env` contains a real-looking `KLAVIYO_OAUTH_CLIENT_SECRET`.

Required action:

- Rotate the Klaviyo OAuth client secret.
- Remove the real secret from local/shared environments.
- Ensure `.env` is never committed.
- Scan git history before any public/private handoff:

```bash
git log --all --full-history -- .env
git grep -n "KLAVIYO_OAUTH_CLIENT_SECRET\|access_token\|refresh_token\|VAULT_TOKEN"
```

### 4. Implement Real Workspace RBAC

The database has `workspace_members`, but there is no complete invite or role model yet.

Required roles:

- owner
- admin
- developer/operator
- viewer

Required permissions:

- create/update/delete workspace
- invite/remove members
- create/update/delete projects
- create/update/delete environments
- create/update/delete credentials
- execute pipelines
- create/revoke deployments
- view logs

Important: project resources should be authorized by workspace membership and role, not only by `user_id`. Current connection and run queries are still owner/user-centric in several places, which is acceptable for single-user ownership but incomplete for shared workspaces.

### 5. Harden Deployment API Keys

Current deployment keys can trigger workflows indefinitely until the deployment is deleted.

Required changes:

- Add key expiry.
- Add key rotation.
- Add last-used timestamp.
- Add created-by user.
- Add revoked-at timestamp instead of hard delete only.
- Add rate limiting per key.
- Add optional IP allowlist.
- Add audit log entry for every public trigger.
- Consider hashing deployment keys with HMAC and an app-level pepper instead of plain SHA-256.

### 6. Protect Temporal UI

Temporal UI is currently routed through APISIX at `/temporal/` without authentication.

Required changes:

- Put Temporal UI behind auth.
- Restrict access by network/VPN/admin role.
- Disable public routing entirely in production if not needed.

### 7. Add Audit Logging

Production needs an append-only audit trail.

Log at minimum:

- login success/failure
- logout
- workspace/project/environment creation
- credential create/update
- pipeline execute
- deployment create/delete/revoke
- public deployment trigger
- OAuth start/callback success/failure
- failed authorization attempts

Do not log secrets, API keys, OAuth tokens, passwords, or full Authorization headers.

### 8. Add Rate Limiting And Abuse Protection

Required limits:

- login attempts per username/IP
- user creation attempts
- credential creation/update
- execute pipeline
- public trigger per deployment key
- OAuth start endpoint

Also add request size limits consistently and reject invalid JSON in public trigger bodies instead of silently ignoring decoder errors.

## Authorization Review

### Can A User Access Another User's Project?

Through the new project-scoped endpoints, a user should not be able to access another user's project unless they are a workspace member. The store queries join through `workspace_members`, and the API checks project/pipeline/environment relationships before execution.

Required tests:

- User A creates workspace/project/environment.
- User B tries to list User A's projects.
- User B tries to get User A's project by ID.
- User B tries to list pipelines by project ID.
- User B tries to list environments by project ID.
- User B tries to execute User A's pipeline ID.
- User B tries to execute User A's pipeline with User B's environment ID.
- User B tries to fetch User A's project run.
- User B tries to create a deployment for User A's pipeline.

All should return `404` or `403`, not data.

### Can A User Run A Pipeline They Do Not Own?

The new scoped execution route checks that the pipeline is accessible to the authenticated user and belongs to the requested project. It also checks the environment belongs to that project.

Still required:

- Add explicit role checks once RBAC exists.
- Add tests for cross-project pipeline/environment mixing.
- Add tests for invited members with view-only roles.

### Can A User Access Another User's Vault Secret?

Users never call Vault directly through the API, so app-level access depends on backend authorization. However, Vault itself does not enforce tenant isolation right now because API and worker use the same dev/root token.

Required production fix:

- Vault policies must prevent broad secret access if an app component is compromised.
- Backend should never accept raw Vault paths from users.
- Secret paths should include tenant hierarchy or be mapped by DB metadata only.

## OAuth And Session Behavior

### App Sessions

Current app sessions expire after `SESSION_TTL_HOURS`, default 24 hours.

Required improvements:

- Add refresh-token/session rotation if long-lived sessions are needed.
- Add device/session management.
- Add logout-all-sessions.
- Add suspicious login detection.
- Add secure cookie option if browser-based auth moves away from bearer token storage.

### Klaviyo OAuth

Klaviyo access tokens are refreshed by the worker when near expiry, using the stored refresh token. This does not mean access never expires. Refresh tokens can expire, be revoked, or fail due to provider policy.

Required improvements:

- Store refresh failures clearly.
- Mark the environment credential as needing reconnect.
- Notify the frontend that OAuth reconnect is required.
- Do not assume "rotational" means permanent.

### OAuth Redirect Safety

`frontend_redirect_url` accepts user-supplied absolute URLs. That can become an open redirect pattern.

Required production fix:

- Enforce an allowlist of frontend callback origins.
- Prefer configured frontend base URL plus known callback paths.

## Data And Secret Lifecycle

### Orphaned Vault Secrets

Metadata can be deleted or cascaded in PostgreSQL, but Vault secrets are not deleted in this code path.

Required changes:

- Add connection delete/revoke endpoint.
- Delete or tombstone Vault secrets when credentials are removed.
- On project/environment deletion, clean up associated Vault secrets.
- Add a periodic orphan-secret reconciliation job.

### Database Backups

Required:

- Automated PostgreSQL backups.
- Restore drills.
- Backup encryption.
- Clear retention policy.
- Separate backup credentials.

### Vault Backups

Required:

- Automated Vault storage backups or raft snapshots.
- Restore drills.
- Secure recovery key management.

## Network And Infrastructure Hardening

Required before production:

- Do not expose PostgreSQL, MySQL, Vault, or Temporal ports outside the private network.
- Put API behind TLS.
- Add security headers in APISIX.
- Restrict APISIX routes to only required public endpoints.
- Use production-grade reverse proxy config and request logging.
- Pin Docker images by digest or use a controlled image update process.
- Run containers as non-root where possible.
- Add container resource limits.
- Add health checks for API and worker.
- Add restart alerting, not just restart policies.

## API Hardening

Required:

- Standardize `403` vs `404` behavior for authorization failures.
- Avoid returning raw internal errors to clients.
- Add pagination parameters to list endpoints.
- Validate names and lengths for workspace/project/environment/deployment names.
- Add idempotency where duplicate creates would be harmful.
- Add structured error codes.
- Add request IDs.
- Add CORS policy if browser frontend calls API directly.
- Add response security headers.

## Workflow And Temporal Hardening

Required:

- Add workflow-level authorization assumptions in tests.
- Do not expose Temporal UI publicly.
- Consider separate Temporal namespace per environment or tenant only if operationally justified.
- Add workflow cancellation endpoint with authorization.
- Add retry/timeout policy review for production Klaviyo limits.
- Add dead-letter or alerting for repeated failures.

## Observability

Required:

- Structured application logs.
- Metrics for API latency/error rates.
- Metrics for workflow queue depth and failure rate.
- Metrics for credential failures/OAuth refresh failures.
- Alerting for Vault errors.
- Alerting for database errors.
- Alerting for public trigger abuse.

## Testing Required Before Production

Add automated tests for:

- Cross-user workspace access denial.
- Cross-user project access denial.
- Cross-project pipeline/environment mismatch denial.
- Cross-user run access denial.
- Cross-user deployment access denial.
- Multiple credentials in one environment requiring `connection_id`.
- Public trigger creates run scoped to deployment project/pipeline/environment.
- Revoked/deleted deployment key no longer works.
- OAuth callback cannot create a connection under the wrong project/environment.
- Vault failures do not leak secrets in API errors.
- Invalid JSON is rejected consistently.
- Session expiry denies access.

## Recommended Production Milestones

### Milestone 1: Secure Single-Tenant Production

- Real Vault, no dev mode.
- No root tokens in services.
- TLS for public API.
- Rotate exposed secrets.
- Lock down Temporal UI.
- Add audit logs.
- Add deployment key expiry/rate limits.

### Milestone 2: Secure Multi-User Workspaces

- Implement invites.
- Implement RBAC roles.
- Convert connection/run/deployment queries from owner-only assumptions to workspace membership plus role checks.
- Add authorization test suite.

### Milestone 3: Operational Readiness

- Backups and restore drills.
- Metrics and alerting.
- Dependency/image scanning.
- Incident response runbook.
- Secret rotation runbook.

## Bottom Line

The new hierarchy is a solid application-level foundation, but it is not enough by itself. The two biggest production blockers are:

1. Vault must stop running in dev/root-token mode.
2. Workspace RBAC and authorization tests must be completed before shared customer workspaces are allowed.

Until those are done, treat this as a prototype handling sensitive credentials, not a production-secure system.
