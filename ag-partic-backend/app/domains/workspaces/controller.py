from fastapi import Request

from ...common import auth_context, error, get_store, json_body, json_response
from ...repositories.store import NotFound
from .repo import WorkspaceRepo


class WorkspaceController:
    def __init__(self, request: Request) -> None:
        self.request = request
        self.repo = WorkspaceRepo(get_store(request))

    async def list_workspaces(self):
        return {"workspaces": self.repo.list_workspaces(auth_context(self.request)["user_id"])}

    async def create_workspace(self):
        try:
            body = await json_body(self.request, {"name"})
        except ValueError as exc:
            return error(400, str(exc))
        workspace = self.repo.create_workspace(auth_context(self.request)["user_id"], str(body.get("name") or ""))
        return json_response(201, workspace)

    async def get_workspace(self, workspace_id: str):
        try:
            return self.repo.get_workspace(auth_context(self.request)["user_id"], workspace_id)
        except NotFound:
            return error(404, "workspace not found")

    async def list_workspace_projects(self, workspace_id: str):
        user_id = auth_context(self.request)["user_id"]
        try:
            self.repo.get_workspace(user_id, workspace_id)
        except NotFound:
            return error(404, "workspace not found")
        return {"projects": self.repo.list_projects(user_id, workspace_id)}

    async def create_workspace_project(self, workspace_id: str):
        try:
            body = await json_body(self.request, {"name"})
        except ValueError as exc:
            return error(400, str(exc))
        try:
            project, pipeline = self.repo.create_project(
                auth_context(self.request)["user_id"], workspace_id, str(body.get("name") or "")
            )
        except NotFound:
            return error(404, "workspace not found")
        except ValueError as exc:
            return error(400, str(exc))
        return json_response(201, {"project": project, "default_pipeline": pipeline})
