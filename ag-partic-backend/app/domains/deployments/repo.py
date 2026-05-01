from typing import Any

from ...repositories.store import Store


class DeploymentRepo:
    def __init__(self, store: Store) -> None:
        self.store = store

    def get_connection(self, user_id: str, connection_id: str) -> dict[str, Any]:
        return self.store.get_connection(user_id, connection_id)

    def get_connection_in_environment(self, user_id: str, environment_id: str, connection_id: str) -> dict[str, Any]:
        return self.store.get_connection_in_environment(user_id, environment_id, connection_id)

    def list_connections_by_environment(self, user_id: str, environment_id: str):
        return self.store.list_connections_by_environment(user_id, environment_id)

    def create_deployment(self, dep: dict[str, Any]) -> dict[str, Any]:
        return self.store.create_deployment(dep)

    def list_deployments(self, user_id: str):
        return self.store.list_deployments(user_id)

    def get_project(self, user_id: str, project_id: str):
        return self.store.get_project(user_id, project_id)

    def list_project_deployments(self, user_id: str, project_id: str):
        return self.store.list_project_deployments(user_id, project_id)

    def list_environment_deployments(self, user_id: str, environment_id: str):
        return self.store.list_environment_deployments(user_id, environment_id)

    def get_deployment(self, user_id: str, deployment_id: str) -> dict[str, Any]:
        return self.store.get_deployment(user_id, deployment_id)

    def get_deployment_by_api_key_hash(self, key_hash: str) -> dict[str, Any]:
        return self.store.get_deployment_by_api_key_hash(key_hash)

    def delete_deployment(self, user_id: str, deployment_id: str) -> None:
        self.store.delete_deployment(user_id, deployment_id)

    def list_runs_by_deployment(self, user_id: str, deployment_id: str):
        return self.store.list_runs_by_deployment(user_id, deployment_id, 50, 0)
