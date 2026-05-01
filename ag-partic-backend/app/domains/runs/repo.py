from typing import Any

from ...repositories.store import Store


class RunRepo:
    def __init__(self, store: Store) -> None:
        self.store = store

    def get_connection(self, user_id: str, connection_id: str) -> dict[str, Any]:
        return self.store.get_connection(user_id, connection_id)

    def get_last_successful_run(self, user_id: str, connection_id: str) -> dict[str, Any]:
        return self.store.get_last_successful_run(user_id, connection_id)

    def create_scoped_run(
        self,
        user_id: str,
        project_id: str,
        pipeline_id: str,
        environment_id: str,
        connection_id: str,
        workflow_id: str,
        sync_type: str,
        deployment_id: str,
    ) -> dict[str, Any]:
        return self.store.create_scoped_run(
            user_id, project_id, pipeline_id, environment_id, connection_id, workflow_id, sync_type, deployment_id
        )

    def mark_run_failed(self, run_id: str, message: str) -> None:
        self.store.mark_run_failed(run_id, message)

    def mark_run_started(self, run_id: str) -> None:
        self.store.mark_run_started(run_id)

    def mark_run_completed(self, run_id: str, total_profiles: int, total_upserted: int) -> None:
        self.store.mark_run_completed(run_id, total_profiles, total_upserted)

    def set_run_klaviyo_total(self, run_id: str, total: int) -> None:
        self.store.set_run_klaviyo_total(run_id, total)

    def update_run_progress(self, run_id: str, total_profiles: int, total_upserted: int) -> None:
        self.store.update_run_progress(run_id, total_profiles, total_upserted)

    def set_run_temporal_run_id(self, run_id: str, temporal_run_id: str) -> None:
        self.store.set_run_temporal_run_id(run_id, temporal_run_id)

    def get_run(self, user_id: str, run_id: str) -> dict[str, Any]:
        return self.store.get_run(user_id, run_id)

    def get_project(self, user_id: str, project_id: str) -> dict[str, Any]:
        return self.store.get_project(user_id, project_id)

    def list_runs_by_project(self, user_id: str, project_id: str):
        return self.store.list_runs_by_project(user_id, project_id, 50, 0)

    def list_runs_by_environment(self, user_id: str, environment_id: str):
        return self.store.list_runs_by_environment(user_id, environment_id, 50, 0)

    def get_deployment(self, user_id: str, deployment_id: str) -> dict[str, Any]:
        return self.store.get_deployment(user_id, deployment_id)

    def list_pipeline_environment_deployments(self, user_id: str, pipeline_id: str, environment_id: str):
        return self.store.list_pipeline_environment_deployments(user_id, pipeline_id, environment_id)
