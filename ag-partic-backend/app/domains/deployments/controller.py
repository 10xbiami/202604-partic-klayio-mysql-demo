from fastapi import Request, Response

from ...common import (
    auth_context,
    ensure_project_environment,
    ensure_project_pipeline_environment,
    error,
    get_store,
    json_body,
    json_response,
    public_deployment,
)
from ...repositories.store import NotFound
from ...tokens import hash_token, new_token
from ..runs.controller import RunController
from .repo import DeploymentRepo


class DeploymentController:
    def __init__(self, request: Request) -> None:
        self.request = request
        self.repo = DeploymentRepo(get_store(request))

    def resolve_environment_connection(self, user_id: str, environment_id: str, connection_id: str):
        if connection_id:
            conn = self.repo.get_connection_in_environment(user_id, environment_id, connection_id)
            if conn.get("disconnected_at"):
                raise ValueError("connection is disconnected")
            return conn
        active = [c for c in self.repo.list_connections_by_environment(user_id, environment_id) if not c.get("disconnected_at")]
        if not active:
            raise ValueError("environment has no connection credentials")
        if len(active) > 1:
            raise ValueError("connection_id is required because this environment has multiple credentials")
        return active[0]

    async def create_deployment(self):
        try:
            body = await json_body(self.request, {"connection_id", "name"})
        except ValueError as exc:
            return error(400, str(exc))
        connection_id = str(body.get("connection_id") or "")
        name = str(body.get("name") or "").strip()
        if not connection_id or not name:
            return error(400, "connection_id and name are required")
        user_id = auth_context(self.request)["user_id"]
        try:
            self.repo.get_connection(user_id, connection_id)
        except NotFound:
            return error(404, "connection not found")
        raw_key = new_token()
        dep = self.repo.create_deployment(
            {"user_id": user_id, "connection_id": connection_id, "name": name, "api_key_hash": hash_token(raw_key)}
        )
        return json_response(
            201,
            {
                "id": dep["id"],
                "name": dep["name"],
                "connection_id": dep["connection_id"],
                "version": dep["version"],
                "api_key": raw_key,
                "created_at": dep["created_at"],
            },
        )

    async def create_project_deployment(self, project_id: str, pipeline_id: str):
        try:
            body = await json_body(self.request, {"environment_id", "connection_id", "name"})
        except ValueError as exc:
            return error(400, str(exc))
        environment_id = str(body.get("environment_id") or "")
        name = str(body.get("name") or "").strip()
        if not name or not environment_id:
            return error(400, "name and environment_id are required")
        checked = await ensure_project_pipeline_environment(self.request, project_id, pipeline_id, environment_id)
        if checked:
            return checked
        user_id = auth_context(self.request)["user_id"]
        try:
            conn = self.resolve_environment_connection(user_id, environment_id, str(body.get("connection_id") or ""))
        except NotFound:
            return error(404, "connection not found in environment")
        except ValueError as exc:
            return error(400, str(exc))
        raw_key = new_token()
        dep = self.repo.create_deployment(
            {
                "user_id": user_id,
                "project_id": project_id,
                "pipeline_id": pipeline_id,
                "environment_id": environment_id,
                "connection_id": conn["id"],
                "name": name,
                "api_key_hash": hash_token(raw_key),
            }
        )
        return json_response(
            201,
            {
                "id": dep["id"],
                "name": dep["name"],
                "project_id": dep.get("project_id") or "",
                "pipeline_id": dep.get("pipeline_id") or "",
                "environment_id": dep.get("environment_id") or "",
                "connection_id": dep["connection_id"],
                "version": dep["version"],
                "api_key": raw_key,
                "created_at": dep["created_at"],
            },
        )

    async def list_deployments(self):
        deps = self.repo.list_deployments(auth_context(self.request)["user_id"])
        return {"deployments": [public_deployment(dep) for dep in deps]}

    async def list_project_deployments(self, project_id: str):
        user_id = auth_context(self.request)["user_id"]
        try:
            self.repo.get_project(user_id, project_id)
        except NotFound:
            return error(404, "project not found")
        deps = self.repo.list_project_deployments(user_id, project_id)
        return {"project_id": project_id, "deployments": [public_deployment(dep) for dep in deps]}

    async def list_environment_deployments(self, project_id: str, environment_id: str):
        checked = await ensure_project_environment(self.request, project_id, environment_id)
        if checked:
            return checked
        user_id = auth_context(self.request)["user_id"]
        deps = self.repo.list_environment_deployments(user_id, environment_id)
        return {"project_id": project_id, "environment_id": environment_id, "deployments": [public_deployment(dep) for dep in deps]}

    async def get_deployment(self, deployment_id: str):
        try:
            return public_deployment(self.repo.get_deployment(auth_context(self.request)["user_id"], deployment_id))
        except NotFound:
            return error(404, "deployment not found")

    async def get_project_deployment(self, project_id: str, deployment_id: str):
        try:
            dep = self.repo.get_deployment(auth_context(self.request)["user_id"], deployment_id)
            if dep.get("project_id") != project_id:
                raise NotFound()
            return public_deployment(dep)
        except NotFound:
            return error(404, "deployment not found")

    async def delete_deployment(self, deployment_id: str):
        try:
            self.repo.delete_deployment(auth_context(self.request)["user_id"], deployment_id)
        except NotFound:
            return error(404, "deployment not found")
        return Response(status_code=204)

    async def delete_project_deployment(self, project_id: str, deployment_id: str):
        user_id = auth_context(self.request)["user_id"]
        try:
            dep = self.repo.get_deployment(user_id, deployment_id)
            if dep.get("project_id") != project_id:
                raise NotFound()
            self.repo.delete_deployment(user_id, dep["id"])
        except NotFound:
            return error(404, "deployment not found")
        return Response(status_code=204)

    async def list_deployment_runs(self, deployment_id: str):
        user_id = auth_context(self.request)["user_id"]
        try:
            self.repo.get_deployment(user_id, deployment_id)
        except NotFound:
            return error(404, "deployment not found")
        return {"runs": self.repo.list_runs_by_deployment(user_id, deployment_id)}

    async def list_project_deployment_runs(self, project_id: str, deployment_id: str):
        user_id = auth_context(self.request)["user_id"]
        try:
            dep = self.repo.get_deployment(user_id, deployment_id)
            if dep.get("project_id") != project_id:
                raise NotFound()
        except NotFound:
            return error(404, "deployment not found")
        return {"project_id": project_id, "runs": self.repo.list_runs_by_deployment(user_id, deployment_id)}

    async def public_trigger(self):
        raw_key = (self.request.headers.get("X-API-Key") or "").strip()
        if not raw_key:
            return error(401, "X-API-Key header required")
        try:
            dep = self.repo.get_deployment_by_api_key_hash(hash_token(raw_key))
        except NotFound:
            return error(401, "invalid api key")
        try:
            body = await self.request.json()
        except Exception:
            body = {}
        sync_type = str((body or {}).get("sync_type") or "full")
        if sync_type not in {"full", "incremental"}:
            return error(400, "sync_type must be 'full' or 'incremental'")
        return await RunController(self.request).start_sync(
            dep["user_id"],
            dep.get("project_id") or "",
            dep.get("pipeline_id") or "",
            dep.get("environment_id") or "",
            dep["connection_id"],
            dep["id"],
            sync_type,
        )
