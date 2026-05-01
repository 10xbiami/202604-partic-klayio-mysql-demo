from typing import Any

from ...repositories.store import Store


class ConnectionRepo:
    def __init__(self, store: Store) -> None:
        self.store = store

    def list_connections(self, user_id: str) -> list[dict[str, Any]]:
        return self.store.list_connections(user_id)

    def list_connections_by_environment(self, user_id: str, environment_id: str) -> list[dict[str, Any]]:
        return self.store.list_connections_by_environment(user_id, environment_id)

    def get_connection(self, user_id: str, connection_id: str) -> dict[str, Any]:
        return self.store.get_connection(user_id, connection_id)

    def get_connection_in_environment(self, user_id: str, environment_id: str, connection_id: str) -> dict[str, Any]:
        return self.store.get_connection_in_environment(user_id, environment_id, connection_id)

    def update_connection_mysql(
        self, user_id: str, connection_id: str, name: str, host: str, port: int, database: str
    ) -> None:
        self.store.update_connection_mysql(user_id, connection_id, name, host, port, database)

    def disconnect_connection(self, user_id: str, connection_id: str) -> None:
        self.store.disconnect_connection(user_id, connection_id)

    def list_runs_by_connection(self, user_id: str, connection_id: str):
        return self.store.list_runs_by_connection(user_id, connection_id, 50, 0)

    def list_environment_deployments(self, user_id: str, environment_id: str):
        return self.store.list_environment_deployments(user_id, environment_id)
