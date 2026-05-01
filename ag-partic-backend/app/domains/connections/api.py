from fastapi import APIRouter, Request

from .controller import ConnectionController


router = APIRouter()


@router.get("/api/connections")
async def list_connections(request: Request):
    return await ConnectionController(request).list_connections()


@router.patch("/api/connections/{connection_id}")
async def update_connection(request: Request, connection_id: str):
    return await ConnectionController(request).update_connection(connection_id)


@router.get("/api/connections/{connection_id}/runs")
async def list_connection_runs(request: Request, connection_id: str):
    return await ConnectionController(request).list_connection_runs(connection_id)


@router.get("/api/projects/{project_id}/environments/{environment_id}/connections")
async def list_environment_connections(request: Request, project_id: str, environment_id: str):
    return await ConnectionController(request).list_environment_connections(project_id, environment_id)


@router.patch("/api/projects/{project_id}/environments/{environment_id}/connections/{connection_id}")
async def update_environment_connection(
    request: Request, project_id: str, environment_id: str, connection_id: str
):
    return await ConnectionController(request).update_environment_connection(project_id, environment_id, connection_id)


@router.delete("/api/projects/{project_id}/environments/{environment_id}/connections/{connection_id}")
async def disconnect_environment_connection(
    request: Request, project_id: str, environment_id: str, connection_id: str
):
    return await ConnectionController(request).disconnect_environment_connection(project_id, environment_id, connection_id)


@router.get("/api/projects/{project_id}/environments/{environment_id}/connections/{connection_id}/runs")
async def list_environment_connection_runs(
    request: Request, project_id: str, environment_id: str, connection_id: str
):
    return await ConnectionController(request).list_environment_connection_runs(project_id, environment_id, connection_id)
