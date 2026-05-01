from __future__ import annotations

from typing import Any
from urllib.parse import parse_qsl, urlencode, urlparse, urlunparse

from fastapi import Request
from fastapi.encoders import jsonable_encoder
from fastapi.responses import JSONResponse

from temporalio.client import Client as TemporalClient

from .config import Config
from .oauth import OAuthConfig
from .repositories.store import NotFound, Store
from .tokens import hash_token
from .vault import VaultStore


def json_response(status_code: int, payload: Any) -> JSONResponse:
    return JSONResponse(status_code=status_code, content=jsonable_encoder(payload))


def error(status_code: int, message: str) -> JSONResponse:
    return json_response(status_code, {"error": message})


async def json_body(
    request: Request, fields: set[str], nested: dict[str, set[str]] | None = None
) -> dict[str, Any]:
    try:
        body = await request.json()
    except Exception as exc:
        raise ValueError(f"invalid json: {exc}") from exc
    if not isinstance(body, dict):
        raise ValueError("invalid json: expected object")
    extra = set(body) - fields
    if extra:
        raise ValueError(f"invalid json: unknown field {sorted(extra)[0]}")
    nested = nested or {}
    for key, allowed in nested.items():
        if key in body and body[key] is not None:
            if not isinstance(body[key], dict):
                raise ValueError(f"invalid json: {key} must be an object")
            extra_nested = set(body[key]) - allowed
            if extra_nested:
                raise ValueError(f"invalid json: unknown field {sorted(extra_nested)[0]}")
    return body


def auth_context(request: Request) -> dict[str, str]:
    ctx = getattr(request.state, "auth", None)
    if ctx is None:
        raise RuntimeError("auth context missing")
    return ctx


def get_store(request: Request) -> Store:
    return request.app.state.store


def get_secrets(request: Request) -> VaultStore:
    return request.app.state.secrets


def get_cfg(request: Request) -> Config:
    return request.app.state.cfg


async def get_temporal_client(request: Request) -> TemporalClient:
    if getattr(request.app.state, "temporal", None) is None:
        cfg = get_cfg(request)
        request.app.state.temporal = await TemporalClient.connect(
            cfg.temporal_address, namespace=cfg.temporal_namespace
        )
    return request.app.state.temporal


async def require_auth(request: Request, authorization: str | None) -> JSONResponse | None:
    if not authorization or not authorization.startswith("Bearer "):
        return error(401, "missing bearer token")
    token = authorization.removeprefix("Bearer ").strip()
    try:
        session = get_store(request).get_session(hash_token(token))
    except NotFound:
        return error(401, "invalid or expired token")
    request.state.auth = {
        "user_id": session["user_id"],
        "token_hash": session["token_hash"],
    }
    return None


async def ensure_project_environment(
    request: Request, project_id: str, environment_id: str
) -> JSONResponse | None:
    auth = auth_context(request)
    try:
        env = get_store(request).get_environment(auth["user_id"], environment_id)
    except NotFound:
        return error(404, "environment not found")
    if env["project_id"] != project_id:
        return error(404, "environment not found")
    return None


async def ensure_project_pipeline_environment(
    request: Request, project_id: str, pipeline_id: str, environment_id: str
) -> JSONResponse | None:
    auth = auth_context(request)
    try:
        pipeline = get_store(request).get_pipeline(auth["user_id"], pipeline_id)
    except NotFound:
        return error(404, "pipeline not found")
    if pipeline["project_id"] != project_id:
        return error(404, "pipeline not found")
    return await ensure_project_environment(request, project_id, environment_id)


def public_connection(conn: dict[str, Any]) -> dict[str, Any]:
    return {
        "id": conn["id"],
        "project_id": conn.get("project_id") or "",
        "environment_id": conn.get("environment_id") or "",
        "name": conn["name"],
        "auth_type": conn["auth_type"],
        "mysql_host": conn["mysql_host"],
        "mysql_port": conn["mysql_port"],
        "mysql_database": conn["mysql_database"],
        "created_at": conn.get("created_at"),
    }


def public_connections(
    conns: list[dict[str, Any]], deps: list[dict[str, Any]]
) -> list[dict[str, Any]]:
    deps_by_connection: dict[str, list[dict[str, Any]]] = {}
    for dep in deps:
        deps_by_connection.setdefault(dep["connection_id"], []).append(
            {
                "deployment_id": dep["id"],
                "pipeline_id": dep.get("pipeline_id") or "",
                "version": dep["version"],
                "name": dep["name"],
                "created_at": dep["created_at"],
            }
        )
    out = []
    for conn in conns:
        out.append(
            {
                "id": conn["id"],
                "project_id": conn.get("project_id") or "",
                "environment_id": conn.get("environment_id") or "",
                "name": conn["name"],
                "auth_type": conn["auth_type"],
                "status": "disconnected" if conn.get("disconnected_at") else "connected",
                "mysql_host": conn["mysql_host"],
                "mysql_port": conn["mysql_port"],
                "mysql_database": conn["mysql_database"],
                "created_at": conn["created_at"],
                "disconnected_at": conn.get("disconnected_at"),
                "deployment_versions": deps_by_connection.get(conn["id"], []),
            }
        )
    return out


def public_deployment(dep: dict[str, Any]) -> dict[str, Any]:
    out = {
        "id": dep["id"],
        "connection_id": dep["connection_id"],
        "name": dep["name"],
        "version": dep["version"],
        "created_at": dep["created_at"],
    }
    for key in ("project_id", "pipeline_id", "environment_id"):
        if dep.get(key):
            out[key] = dep[key]
    return out


def oauth_config(cfg: Config) -> OAuthConfig:
    return OAuthConfig(
        authorize_url=cfg.klaviyo_oauth_authorize_url,
        token_url=cfg.klaviyo_oauth_token_url,
        client_id=cfg.klaviyo_oauth_client_id,
        client_secret=cfg.klaviyo_oauth_client_secret,
        redirect_uri=cfg.klaviyo_oauth_redirect_uri,
        scopes=cfg.klaviyo_oauth_scopes,
    )


def add_query(url: str, values: dict[str, str]) -> str:
    parsed = urlparse(url)
    query = dict(parse_qsl(parsed.query, keep_blank_values=True))
    query.update(values)
    return urlunparse(parsed._replace(query=urlencode(query)))
