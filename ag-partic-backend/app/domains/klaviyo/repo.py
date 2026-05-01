from typing import Any

from ...repositories.store import Store


class KlaviyoRepo:
    def __init__(self, store: Store) -> None:
        self.store = store

    def create_connection(self, conn: dict[str, Any]) -> dict[str, Any]:
        return self.store.create_connection(conn)

    def create_oauth_state(self, state: dict[str, Any]) -> None:
        self.store.create_oauth_state(state)

    def get_oauth_state(self, state: str) -> dict[str, Any]:
        return self.store.get_oauth_state(state)

    def delete_oauth_state(self, state: str) -> None:
        self.store.delete_oauth_state(state)
