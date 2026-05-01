from fastapi import Request
from psycopg.errors import UniqueViolation

from ...common import auth_context, error, get_store, json_body, json_response
from ...repositories.store import NotFound
from .repo import ProjectRepo


class ProjectController:
    def __init__(self, request: Request) -> None:
        self.request = request
        self.repo = ProjectRepo(get_store(request))

    async def get_project(self, project_id: str):
        try:
            return self.repo.get_project(auth_context(self.request)["user_id"], project_id)
        except NotFound:
            return error(404, "project not found")

    async def list_project_pipelines(self, project_id: str):
        user_id = auth_context(self.request)["user_id"]
        try:
            self.repo.get_project(user_id, project_id)
        except NotFound:
            return error(404, "project not found")
        return {"pipelines": self.repo.list_pipelines(user_id, project_id)}

    async def list_project_environments(self, project_id: str):
        user_id = auth_context(self.request)["user_id"]
        try:
            self.repo.get_project(user_id, project_id)
        except NotFound:
            return error(404, "project not found")
        return {"environments": self.repo.list_environments(user_id, project_id)}

    async def create_project_environment(self, project_id: str):
        try:
            body = await json_body(self.request, {"name"})
            env = self.repo.create_environment(
                auth_context(self.request)["user_id"], project_id, str(body.get("name") or "")
            )
        except ValueError as exc:
            return error(400, str(exc))
        except NotFound:
            return error(404, "project not found")
        except UniqueViolation:
            return error(409, "environment name already exists in project")
        except Exception as exc:
            if "duplicate" in str(exc):
                return error(409, "environment name already exists in project")
            return error(400, str(exc))
        return json_response(201, env)
