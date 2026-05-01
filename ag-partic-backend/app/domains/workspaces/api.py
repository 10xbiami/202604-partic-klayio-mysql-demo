from fastapi import APIRouter, Request

from .controller import WorkspaceController


router = APIRouter()


@router.get("/api/workspaces")
async def list_workspaces(request: Request):
    return await WorkspaceController(request).list_workspaces()


@router.post("/api/workspaces")
async def create_workspace(request: Request):
    return await WorkspaceController(request).create_workspace()


@router.get("/api/workspaces/{workspace_id}")
async def get_workspace(request: Request, workspace_id: str):
    return await WorkspaceController(request).get_workspace(workspace_id)


@router.get("/api/workspaces/{workspace_id}/projects")
async def list_workspace_projects(request: Request, workspace_id: str):
    return await WorkspaceController(request).list_workspace_projects(workspace_id)


@router.post("/api/workspaces/{workspace_id}/projects")
async def create_workspace_project(request: Request, workspace_id: str):
    return await WorkspaceController(request).create_workspace_project(workspace_id)
