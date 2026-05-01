from __future__ import annotations

import asyncio
from contextlib import asynccontextmanager

from fastapi import FastAPI, Request
from fastapi.middleware.cors import CORSMiddleware

from .config import load_config
from .common import require_auth
from .repositories import Store
from .routers import router
from .vault import VaultStore


def _requires_auth(request: Request) -> bool:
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
    }
    if (request.method, request.url.path) in auth_routes:
        return True
    return (
        request.url.path.startswith("/api/workspaces/")
        or request.url.path.startswith("/api/projects/")
        or request.url.path.startswith("/api/connections/")
        or request.url.path.startswith("/api/runs/")
        or request.url.path.startswith("/api/deployments/")
    )


def create_app() -> FastAPI:
    cfg = load_config()

    @asynccontextmanager
    async def lifespan(app: FastAPI):
        store = None
        last_exc = None
        for _ in range(15):
            try:
                store = Store(cfg.master_database_url)
                store.migrate()
                break
            except Exception as exc:
                last_exc = exc
                if store is not None:
                    store.close()
                await asyncio.sleep(2)
        if store is None:
            raise RuntimeError(f"master db: {last_exc}")
        app.state.cfg = cfg
        app.state.store = store
        app.state.secrets = VaultStore(cfg.vault_addr, cfg.vault_token)
        try:
            yield
        finally:
            store.close()

    app = FastAPI(lifespan=lifespan)
    app.add_middleware(
        CORSMiddleware,
        allow_origins=["*"],
        allow_methods=["GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"],
        allow_headers=["Content-Type", "Authorization", "X-API-Key"],
    )

    @app.middleware("http")
    async def auth_middleware(request: Request, call_next):
        if _requires_auth(request):
            auth_error = await require_auth(request, request.headers.get("Authorization"))
            if auth_error is not None:
                return auth_error
        return await call_next(request)

    app.include_router(router)
    return app


app = create_app()
