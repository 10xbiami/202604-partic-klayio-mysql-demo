from typing import Any

from ...repositories.store import Store


class ProjectRepo:
    def __init__(self, store: Store) -> None:
        self.store = store

    def get_project(self, user_id: str, project_id: str) -> dict[str, Any]:
        return self.store.get_project(user_id, project_id)

    def list_pipelines(self, user_id: str, project_id: str) -> list[dict[str, Any]]:
        return self.store.list_pipelines(user_id, project_id)

    def get_pipeline(self, user_id: str, pipeline_id: str) -> dict[str, Any]:
        return self.store.get_pipeline(user_id, pipeline_id)

    def create_environment(self, user_id: str, project_id: str, name: str) -> dict[str, Any]:
        return self.store.create_environment(user_id, project_id, name)

    def list_environments(self, user_id: str, project_id: str) -> list[dict[str, Any]]:
        return self.store.list_environments(user_id, project_id)
