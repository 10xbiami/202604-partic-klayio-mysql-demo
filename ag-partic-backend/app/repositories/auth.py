from __future__ import annotations

from datetime import datetime, timezone
from typing import Any

from ..tokens import new_id
from .shared import NotFound


class AuthRepository:
    def create_user(self, username: str, password_hash: str) -> dict[str, Any]:
        user = {"id": new_id(), "username": username.strip(), "password_hash": password_hash}
        with self.pool.connection() as conn:
            conn.execute(
                "INSERT INTO users (id, username, password_hash) VALUES (%s, %s, %s)",
                (user["id"], user["username"], user["password_hash"]),
            )
        return user


    def get_user_by_username(self, username: str) -> dict[str, Any]:
        with self.pool.connection() as conn:
            row = conn.execute(
                "SELECT id, username, password_hash FROM users WHERE username = %s",
                (username.strip(),),
            ).fetchone()
        if row is None:
            raise NotFound()
        return row


    def create_session(self, user_id: str, token_hash: str, expires_at: datetime) -> None:
        with self.pool.connection() as conn:
            conn.execute(
                "INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (%s, %s, %s)",
                (token_hash, user_id, expires_at.astimezone(timezone.utc)),
            )


    def get_session(self, token_hash: str) -> dict[str, Any]:
        with self.pool.connection() as conn:
            row = conn.execute(
                "SELECT token_hash, user_id, expires_at FROM sessions WHERE token_hash = %s AND expires_at > now()",
                (token_hash,),
            ).fetchone()
        if row is None:
            raise NotFound()
        return row


    def delete_session(self, token_hash: str) -> None:
        with self.pool.connection() as conn:
            conn.execute("DELETE FROM sessions WHERE token_hash = %s", (token_hash,))


