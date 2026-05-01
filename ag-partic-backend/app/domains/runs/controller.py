from datetime import timezone
from typing import Any

from fastapi import Request

from ...common import (
    auth_context,
    ensure_project_environment,
    ensure_project_pipeline_environment,
    error,
    get_cfg,
    get_store,
    get_temporal_client,
    json_body,
    json_response,
)
from ...repositories.store import NotFound
from ...tokens import new_id
from .repo import RunRepo


class RunController:
    def __init__(self, request: Request) -> None:
        self.request = request
        self.repo = RunRepo(get_store(request))

    async def start_sync(
        self,
        user_id: str,
        project_id: str,
        pipeline_id: str,
        environment_id: str,
        connection_id: str,
        deployment_id: str,
        sync_type: str,
    ):
        if not sync_type:
            sync_type = "full"
        if sync_type not in {"full", "incremental"}:
            return error(400, "sync_type must be 'full' or 'incremental'")
        try:
            conn = self.repo.get_connection(user_id, connection_id)
        except NotFound:
            return error(404, "connection not found")
        if conn.get("disconnected_at"):
            return error(400, "connection is disconnected")
        since_timestamp = ""
        if sync_type == "incremental":
            try:
                last = self.repo.get_last_successful_run(user_id, connection_id)
                if last.get("completed_at"):
                    since_timestamp = last["completed_at"].astimezone(timezone.utc).isoformat().replace("+00:00", "Z")
                else:
                    sync_type = "full"
            except NotFound:
                sync_type = "full"
        workflow_id = "klaviyo-sync-" + new_id()
        run = self.repo.create_scoped_run(
            user_id, project_id, pipeline_id, environment_id, connection_id, workflow_id, sync_type, deployment_id
        )
        payload = {
            "UserID": user_id,
            "ProjectID": project_id,
            "PipelineID": pipeline_id,
            "EnvironmentID": environment_id,
            "ConnectionID": connection_id,
            "VaultPath": conn["vault_path"],
            "RunID": run["id"],
            "DeploymentID": deployment_id,
            "SyncType": sync_type,
            "SinceTimestamp": since_timestamp,
        }
        cfg = get_cfg(self.request)
        try:
            temporal = await get_temporal_client(self.request)
            handle = await temporal.start_workflow(
                "KlaviyoSyncWorkflow",
                payload,
                id=workflow_id,
                task_queue=cfg.temporal_task_queue,
            )
            temporal_run_id = (
                getattr(handle, "result_run_id", None)
                or getattr(handle, "first_execution_run_id", None)
                or getattr(handle, "run_id", "")
                or ""
            )
        except Exception as exc:
            self.repo.mark_run_failed(run["id"], str(exc))
            return error(502, f"workflow start failed: {exc}")
        self.repo.set_run_temporal_run_id(run["id"], temporal_run_id)
        return json_response(
            202,
            {
                "run_id": run["id"],
                "status": "queued",
                "sync_type": sync_type,
                "project_id": project_id,
                "pipeline_id": pipeline_id,
                "environment_id": environment_id,
                "connection_id": connection_id,
                "deployment_id": deployment_id,
                "workflow_id": workflow_id,
                "temporal_run_id": temporal_run_id,
            },
        )

    async def execute(self):
        try:
            body = await json_body(self.request, {"connection_id", "sync_type"})
        except ValueError as exc:
            return error(400, str(exc))
        connection_id = str(body.get("connection_id") or "")
        if not connection_id:
            return error(400, "connection_id is required")
        user_id = auth_context(self.request)["user_id"]
        try:
            self.repo.get_connection(user_id, connection_id)
        except NotFound:
            return error(404, "connection not found")
        return await self.start_sync(user_id, "", "", "", connection_id, "", str(body.get("sync_type") or "full"))

    def resolve_pipeline_deployment(
        self, user_id: str, project_id: str, pipeline_id: str, environment_id: str, deployment_id: str
    ) -> dict[str, Any]:
        if deployment_id:
            dep = self.repo.get_deployment(user_id, deployment_id)
            if dep.get("project_id") != project_id or dep.get("pipeline_id") != pipeline_id:
                raise NotFound()
            if environment_id and dep.get("environment_id") != environment_id:
                raise ValueError("deployment does not belong to environment")
            return dep
        deps = self.repo.list_pipeline_environment_deployments(user_id, pipeline_id, environment_id)
        if not deps:
            raise ValueError("pipeline must be deployed to this environment before it can run")
        if len(deps) > 1:
            raise ValueError("deployment_id is required because this pipeline has multiple deployed versions in the environment")
        return deps[0]

    async def execute_project_pipeline(self, project_id: str, pipeline_id: str):
        try:
            body = await json_body(self.request, {"environment_id", "deployment_id", "sync_type"})
        except ValueError as exc:
            return error(400, str(exc))
        environment_id = str(body.get("environment_id") or "")
        deployment_id = str(body.get("deployment_id") or "")
        if not environment_id and not deployment_id:
            return error(400, "environment_id is required")
        user_id = auth_context(self.request)["user_id"]
        try:
            if not deployment_id:
                checked = await ensure_project_pipeline_environment(self.request, project_id, pipeline_id, environment_id)
                if checked:
                    return checked
            dep = self.resolve_pipeline_deployment(user_id, project_id, pipeline_id, environment_id, deployment_id)
            if deployment_id:
                checked = await ensure_project_pipeline_environment(self.request, project_id, pipeline_id, dep["environment_id"])
                if checked:
                    return checked
        except NotFound:
            return error(404, "deployment not found")
        except ValueError as exc:
            return error(400, str(exc))
        return await self.start_sync(
            user_id,
            dep.get("project_id") or "",
            dep.get("pipeline_id") or "",
            dep.get("environment_id") or "",
            dep["connection_id"],
            dep["id"],
            str(body.get("sync_type") or "full"),
        )

    async def get_run(self, run_id: str):
        try:
            return self.repo.get_run(auth_context(self.request)["user_id"], run_id)
        except NotFound:
            return error(404, "run not found")

    async def list_project_runs(self, project_id: str):
        user_id = auth_context(self.request)["user_id"]
        try:
            self.repo.get_project(user_id, project_id)
        except NotFound:
            return error(404, "project not found")
        return {"project_id": project_id, "runs": self.repo.list_runs_by_project(user_id, project_id)}

    async def get_project_run(self, project_id: str, run_id: str):
        user_id = auth_context(self.request)["user_id"]
        try:
            self.repo.get_project(user_id, project_id)
        except NotFound:
            return error(404, "project not found")
        try:
            run = self.repo.get_run(user_id, run_id)
        except NotFound:
            return error(404, "run not found")
        if run.get("project_id") != project_id:
            return error(404, "run not found")
        return run

    async def list_environment_runs(self, project_id: str, environment_id: str):
        checked = await ensure_project_environment(self.request, project_id, environment_id)
        if checked:
            return checked
        user_id = auth_context(self.request)["user_id"]
        return {
            "project_id": project_id,
            "environment_id": environment_id,
            "runs": self.repo.list_runs_by_environment(user_id, environment_id),
        }

    def _authorize_worker(self):
        token = self.request.headers.get("X-Worker-Token", "")
        if token != get_cfg(self.request).worker_api_token:
            return error(401, "invalid worker token")
        return None

    async def worker_started(self, run_id: str):
        denied = self._authorize_worker()
        if denied:
            return denied
        self.repo.mark_run_started(run_id)
        return {"status": "ok"}

    async def worker_completed(self, run_id: str):
        denied = self._authorize_worker()
        if denied:
            return denied
        try:
            body = await json_body(self.request, {"total_profiles", "total_upserted"})
        except ValueError as exc:
            return error(400, str(exc))
        self.repo.mark_run_completed(run_id, int(body.get("total_profiles") or 0), int(body.get("total_upserted") or 0))
        return {"status": "ok"}

    async def worker_failed(self, run_id: str):
        denied = self._authorize_worker()
        if denied:
            return denied
        try:
            body = await json_body(self.request, {"error"})
        except ValueError as exc:
            return error(400, str(exc))
        self.repo.mark_run_failed(run_id, str(body.get("error") or ""))
        return {"status": "ok"}

    async def worker_klaviyo_total(self, run_id: str):
        denied = self._authorize_worker()
        if denied:
            return denied
        try:
            body = await json_body(self.request, {"total"})
        except ValueError as exc:
            return error(400, str(exc))
        self.repo.set_run_klaviyo_total(run_id, int(body.get("total") or 0))
        return {"status": "ok"}

    async def worker_progress(self, run_id: str):
        denied = self._authorize_worker()
        if denied:
            return denied
        try:
            body = await json_body(self.request, {"total_profiles", "total_upserted"})
        except ValueError as exc:
            return error(400, str(exc))
        self.repo.update_run_progress(run_id, int(body.get("total_profiles") or 0), int(body.get("total_upserted") or 0))
        return {"status": "ok"}
