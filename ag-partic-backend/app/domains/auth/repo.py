from datetime import datetime
from typing import Any

from ...repositories.store import Store


class AuthRepo:
    def __init__(self, store: Store) -> None:
        self.store = store

    def create_user(self, username: str, password_hash: str) -> dict[str, Any]:
        return self.store.create_user(username, password_hash)

    def get_user_by_username(self, username: str) -> dict[str, Any]:
        return self.store.get_user_by_username(username)

    def create_session(self, user_id: str, token_hash: str, expires_at: datetime) -> None:
        self.store.create_session(user_id, token_hash, expires_at)

    def delete_session(self, token_hash: str) -> None:
        self.store.delete_session(token_hash)
