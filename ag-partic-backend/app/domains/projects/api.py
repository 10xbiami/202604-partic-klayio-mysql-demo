from fastapi import APIRouter, Request

from .controller import ProjectController


router = APIRouter()


@router.get("/api/projects/{project_id}")
async def get_project(request: Request, project_id: str):
    return await ProjectController(request).get_project(project_id)


@router.get("/api/projects/{project_id}/pipelines")
async def list_project_pipelines(request: Request, project_id: str):
    return await ProjectController(request).list_project_pipelines(project_id)


@router.get("/api/projects/{project_id}/environments")
async def list_project_environments(request: Request, project_id: str):
    return await ProjectController(request).list_project_environments(project_id)


@router.post("/api/projects/{project_id}/environments")
async def create_project_environment(request: Request, project_id: str):
    return await ProjectController(request).create_project_environment(project_id)
