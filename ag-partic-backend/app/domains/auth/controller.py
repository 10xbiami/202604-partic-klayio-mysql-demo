from datetime import datetime, timedelta, timezone

import bcrypt
from fastapi import Request, Response
from psycopg.errors import UniqueViolation

from ...common import auth_context, error, get_cfg, get_store, json_body, json_response
from ...repositories.store import NotFound
from ...tokens import hash_token, new_token
from .repo import AuthRepo


class AuthController:
    def __init__(self, request: Request) -> None:
        self.request = request
        self.repo = AuthRepo(get_store(request))

    async def create_user(self):
        try:
            body = await json_body(self.request, {"username", "password"})
        except ValueError as exc:
            return error(400, str(exc))
        username = str(body.get("username") or "").strip()
        password = str(body.get("password") or "")
        if len(username) < 3 or len(password) < 8:
            return error(400, "username must be at least 3 chars and password at least 8 chars")
        password_hash = bcrypt.hashpw(password.encode(), bcrypt.gensalt()).decode()
        try:
            user = self.repo.create_user(username, password_hash)
        except UniqueViolation:
            return error(409, "username already exists")
        except Exception as exc:
            if "duplicate" in str(exc):
                return error(409, "username already exists")
            return error(500, str(exc))
        return json_response(201, {"id": user["id"], "username": user["username"]})

    async def login(self):
        try:
            body = await json_body(self.request, {"username", "password"})
        except ValueError as exc:
            return error(400, str(exc))
        try:
            user = self.repo.get_user_by_username(str(body.get("username") or ""))
        except NotFound:
            return error(401, "invalid username or password")
        if not bcrypt.checkpw(str(body.get("password") or "").encode(), user["password_hash"].encode()):
            return error(401, "invalid username or password")
        token = new_token()
        expires_at = datetime.now(timezone.utc) + timedelta(hours=get_cfg(self.request).session_ttl_hours)
        self.repo.create_session(user["id"], hash_token(token), expires_at)
        return {"token": token, "expires_at": expires_at.isoformat().replace("+00:00", "Z")}

    async def logout(self):
        self.repo.delete_session(auth_context(self.request)["token_hash"])
        return Response(status_code=204)
