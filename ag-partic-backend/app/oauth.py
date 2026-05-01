import base64
import hashlib
import secrets
import time
from dataclasses import dataclass
from urllib.parse import urlencode, urlparse, urlunparse, parse_qsl

import httpx


@dataclass
class OAuthConfig:
    authorize_url: str
    token_url: str
    client_id: str
    client_secret: str
    redirect_uri: str
    scopes: str


def new_pkce() -> tuple[str, str]:
    verifier = base64.urlsafe_b64encode(secrets.token_bytes(32)).rstrip(b"=").decode()
    digest = hashlib.sha256(verifier.encode()).digest()
    challenge = base64.urlsafe_b64encode(digest).rstrip(b"=").decode()
    return verifier, challenge


def authorization_url(cfg: OAuthConfig, state: str, code_challenge: str) -> str:
    if not cfg.client_id:
        raise ValueError("klaviyo oauth client id is not configured")
    if not cfg.redirect_uri:
        raise ValueError("klaviyo oauth redirect uri is not configured")
    parsed = urlparse(cfg.authorize_url)
    query = dict(parse_qsl(parsed.query, keep_blank_values=True))
    query.update(
        {
            "response_type": "code",
            "client_id": cfg.client_id,
            "redirect_uri": cfg.redirect_uri,
            "scope": cfg.scopes,
            "state": state,
            "code_challenge_method": "S256",
            "code_challenge": code_challenge,
        }
    )
    return urlunparse(parsed._replace(query=urlencode(query)))


async def exchange_code(
    cfg: OAuthConfig, code: str, code_verifier: str
) -> dict[str, object]:
    data = {
        "grant_type": "authorization_code",
        "code": code,
        "code_verifier": code_verifier,
        "redirect_uri": cfg.redirect_uri,
    }
    return await _token_request(cfg, data)


async def _token_request(cfg: OAuthConfig, data: dict[str, str]) -> dict[str, object]:
    if not cfg.client_id or not cfg.client_secret:
        raise ValueError("klaviyo oauth client id/secret is not configured")
    async with httpx.AsyncClient(timeout=30) as client:
        resp = await client.post(
            cfg.token_url,
            data=data,
            auth=(cfg.client_id, cfg.client_secret),
            headers={"Accept": "application/json"},
        )
    if resp.status_code < 200 or resp.status_code > 299:
        try:
            body = resp.json()
        except ValueError:
            body = {}
        if body.get("error"):
            raise ValueError(
                f"klaviyo oauth token request failed: {body.get('error')} {body.get('error_description', '')}"
            )
        raise ValueError(f"klaviyo oauth token request failed: status {resp.status_code}")
    body = resp.json()
    if not body.get("access_token"):
        raise ValueError("klaviyo oauth token response missing access_token")
    return {
        "access_token": body["access_token"],
        "refresh_token": body.get("refresh_token", ""),
        "token_type": body.get("token_type") or "bearer",
        "scope": body.get("scope", ""),
        "expires_at": int(time.time()) + int(body.get("expires_in") or 0),
    }


def normalize_scopes(scopes: str) -> str:
    seen: set[str] = set()
    ordered: list[str] = []
    for scope in scopes.split():
        if scope and scope not in seen:
            seen.add(scope)
            ordered.append(scope)
    for required in ("accounts:read", "profiles:read"):
        if required not in seen:
            ordered.insert(0, required)
            seen.add(required)
    return " ".join(ordered)
