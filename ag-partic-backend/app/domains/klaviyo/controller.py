from datetime import datetime, timedelta, timezone
from urllib.parse import urlparse

from fastapi import Request
from fastapi.responses import RedirectResponse

from ...common import (
    add_query,
    auth_context,
    ensure_project_environment,
    error,
    get_cfg,
    get_secrets,
    get_store,
    json_body,
    json_response,
    oauth_config,
)
from ...oauth import authorization_url, exchange_code, new_pkce, normalize_scopes
from ...repositories.store import NotFound
from ...tokens import new_id, new_token
from ...vault import ConnectionSecrets, connection_path
from .repo import KlaviyoRepo


class KlaviyoController:
    def __init__(self, request: Request) -> None:
        self.request = request
        self.repo = KlaviyoRepo(get_store(request))

    async def connect(self, project_id: str = "", environment_id: str = ""):
        try:
            body = await json_body(
                self.request,
                {"name", "klaviyo_api_key", "mysql"},
                {"mysql": {"host", "port", "database", "username", "password"}},
            )
        except ValueError as exc:
            return error(400, str(exc))
        mysql = body.get("mysql") or {}
        name = str(body.get("name") or "").strip() or "default"
        port = int(mysql.get("port") or 3306)
        if (
            not body.get("klaviyo_api_key")
            or not mysql.get("host")
            or not mysql.get("database")
            or not mysql.get("username")
            or not mysql.get("password")
        ):
            return error(400, "klaviyo_api_key and mysql host/database/username/password are required")
        auth = auth_context(self.request)
        connection_id = new_id()
        vault_path = connection_path(auth["user_id"], connection_id)
        try:
            get_secrets(self.request).save_connection(
                vault_path,
                ConnectionSecrets(
                    auth_type="api_key",
                    klaviyo_api_key=str(body["klaviyo_api_key"]),
                    mysql_host=str(mysql["host"]),
                    mysql_port=port,
                    mysql_database=str(mysql["database"]),
                    mysql_username=str(mysql["username"]),
                    mysql_password=str(mysql["password"]),
                ),
            )
        except Exception as exc:
            return error(502, f"vault write failed: {exc}")
        conn = self.repo.create_connection(
            {
                "id": connection_id,
                "user_id": auth["user_id"],
                "project_id": project_id,
                "environment_id": environment_id,
                "name": name,
                "vault_path": vault_path,
                "auth_type": "api_key",
                "mysql_host": str(mysql["host"]),
                "mysql_port": port,
                "mysql_database": str(mysql["database"]),
            }
        )
        return json_response(
            201,
            {
                "connection_id": conn["id"],
                "name": conn["name"],
                "project_id": conn.get("project_id") or "",
                "environment_id": conn.get("environment_id") or "",
                "mysql_host": conn["mysql_host"],
                "mysql_port": conn["mysql_port"],
                "mysql_database": conn["mysql_database"],
            },
        )

    async def connect_environment(self, project_id: str, environment_id: str):
        checked = await ensure_project_environment(self.request, project_id, environment_id)
        if checked:
            return checked
        return await self.connect(project_id, environment_id)

    async def oauth_start(self, project_id: str = "", environment_id: str = ""):
        cfg = get_cfg(self.request)
        if not cfg.klaviyo_oauth_client_id or not cfg.klaviyo_oauth_client_secret:
            return error(500, "klaviyo oauth client id/secret is not configured")
        try:
            body = await json_body(
                self.request,
                {"name", "scope", "frontend_redirect_url", "mysql"},
                {"mysql": {"host", "port", "database", "username", "password"}},
            )
        except ValueError as exc:
            return error(400, str(exc))
        mysql = body.get("mysql") or {}
        name = str(body.get("name") or "").strip() or "default-oauth"
        scope = normalize_scopes(str(body.get("scope") or cfg.klaviyo_oauth_scopes))
        port = int(mysql.get("port") or 3306)
        frontend_redirect_url = str(body.get("frontend_redirect_url") or "")
        if not mysql.get("host") or not mysql.get("database") or not mysql.get("username") or not mysql.get("password"):
            return error(400, "mysql host/database/username/password are required")
        if frontend_redirect_url:
            parsed = urlparse(frontend_redirect_url)
            if not ((parsed.scheme and parsed.netloc) or frontend_redirect_url.startswith("/")):
                return error(400, "frontend_redirect_url must be a valid absolute or root-relative URL")
        code_verifier, code_challenge = new_pkce()
        state = new_token()
        auth = auth_context(self.request)
        connection_id = new_id()
        vault_path = connection_path(auth["user_id"], connection_id)
        try:
            get_secrets(self.request).save_connection(
                vault_path,
                ConnectionSecrets(
                    auth_type="oauth",
                    mysql_host=str(mysql["host"]),
                    mysql_port=port,
                    mysql_database=str(mysql["database"]),
                    mysql_username=str(mysql["username"]),
                    mysql_password=str(mysql["password"]),
                ),
            )
        except Exception as exc:
            return error(502, f"vault write failed: {exc}")
        oauth_cfg = oauth_config(cfg)
        oauth_cfg.scopes = scope
        try:
            auth_url = authorization_url(oauth_cfg, state, code_challenge)
        except Exception as exc:
            return error(500, str(exc))
        expires_at = datetime.now(timezone.utc) + timedelta(minutes=10)
        self.repo.create_oauth_state(
            {
                "state": state,
                "user_id": auth["user_id"],
                "project_id": project_id,
                "environment_id": environment_id,
                "connection_id": connection_id,
                "name": name,
                "vault_path": vault_path,
                "code_verifier": code_verifier,
                "redirect_uri": cfg.klaviyo_oauth_redirect_uri,
                "frontend_redirect_url": frontend_redirect_url,
                "mysql_host": str(mysql["host"]),
                "mysql_port": port,
                "mysql_database": str(mysql["database"]),
                "expires_at": expires_at,
            }
        )
        return {
            "authorization_url": auth_url,
            "state": state,
            "connection_id": connection_id,
            "project_id": project_id,
            "environment_id": environment_id,
            "redirect_uri": cfg.klaviyo_oauth_redirect_uri,
            "frontend_redirect_url": frontend_redirect_url,
            "expires_at": expires_at.isoformat().replace("+00:00", "Z"),
        }

    async def oauth_start_environment(self, project_id: str, environment_id: str):
        checked = await ensure_project_environment(self.request, project_id, environment_id)
        if checked:
            return checked
        return await self.oauth_start(project_id, environment_id)

    async def oauth_callback(self):
        params = self.request.query_params
        state_value = params.get("state", "")
        if params.get("error"):
            if state_value:
                try:
                    pending = self.repo.get_oauth_state(state_value)
                    if pending.get("frontend_redirect_url"):
                        return RedirectResponse(
                            add_query(
                                pending["frontend_redirect_url"],
                                {"status": "failed", "error": f"{params.get('error')}: {params.get('error_description', '')}"},
                            ),
                            status_code=302,
                        )
                except NotFound:
                    pass
            return error(400, f"{params.get('error')}: {params.get('error_description', '')}")
        code = params.get("code", "")
        if not code or not state_value:
            return error(400, "code and state are required")
        try:
            pending = self.repo.get_oauth_state(state_value)
        except NotFound:
            return error(400, "oauth state is invalid or expired")
        cfg = get_cfg(self.request)
        oauth_cfg = oauth_config(cfg)
        oauth_cfg.redirect_uri = pending["redirect_uri"]
        try:
            tokens = await exchange_code(oauth_cfg, code, pending["code_verifier"])
            secrets = get_secrets(self.request).load_connection(pending["vault_path"])
            secrets.auth_type = "oauth"
            secrets.access_token = str(tokens["access_token"])
            secrets.refresh_token = str(tokens["refresh_token"])
            secrets.token_type = str(tokens["token_type"])
            secrets.scope = str(tokens["scope"])
            secrets.expires_at = int(tokens["expires_at"])
            get_secrets(self.request).save_connection(pending["vault_path"], secrets)
            conn = self.repo.create_connection(
                {
                    "id": pending["connection_id"],
                    "user_id": pending["user_id"],
                    "project_id": pending.get("project_id") or "",
                    "environment_id": pending.get("environment_id") or "",
                    "name": pending["name"],
                    "vault_path": pending["vault_path"],
                    "auth_type": "oauth",
                    "mysql_host": pending["mysql_host"],
                    "mysql_port": pending["mysql_port"],
                    "mysql_database": pending["mysql_database"],
                }
            )
            self.repo.delete_oauth_state(pending["state"])
        except Exception as exc:
            if pending.get("frontend_redirect_url"):
                return RedirectResponse(
                    add_query(pending["frontend_redirect_url"], {"status": "failed", "error": str(exc)}),
                    status_code=302,
                )
            return error(502, str(exc))
        if pending.get("frontend_redirect_url"):
            return RedirectResponse(
                add_query(
                    pending["frontend_redirect_url"],
                    {
                        "status": "connected",
                        "connection_id": conn["id"],
                        "project_id": conn.get("project_id") or "",
                        "environment_id": conn.get("environment_id") or "",
                        "auth_type": conn["auth_type"],
                        "name": conn["name"],
                    },
                ),
                status_code=302,
            )
        return {
            "connection_id": conn["id"],
            "project_id": conn.get("project_id") or "",
            "environment_id": conn.get("environment_id") or "",
            "name": conn["name"],
            "auth_type": conn["auth_type"],
            "mysql_host": conn["mysql_host"],
            "mysql_port": conn["mysql_port"],
            "mysql_database": conn["mysql_database"],
            "scope": tokens["scope"],
            "expires_at": datetime.fromtimestamp(int(tokens["expires_at"]), tz=timezone.utc)
            .isoformat()
            .replace("+00:00", "Z"),
        }
