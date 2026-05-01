from typing import Any

from ...repositories.store import Store


class WorkspaceRepo:
    def __init__(self, store: Store) -> None:
        self.store = store

    def create_workspace(self, user_id: str, name: str) -> dict[str, Any]:
        return self.store.create_workspace(user_id, name)

    def list_workspaces(self, user_id: str) -> list[dict[str, Any]]:
        return self.store.list_workspaces(user_id)

    def get_workspace(self, user_id: str, workspace_id: str) -> dict[str, Any]:
        return self.store.get_workspace(user_id, workspace_id)

    def create_project(self, user_id: str, workspace_id: str, name: str):
        return self.store.create_project(user_id, workspace_id, name)

    def list_projects(self, user_id: str, workspace_id: str) -> list[dict[str, Any]]:
        return self.store.list_projects(user_id, workspace_id)
