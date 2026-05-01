from fastapi import APIRouter, Request

from .controller import DeploymentController


router = APIRouter()


@router.post("/api/deployments")
async def create_deployment(request: Request):
    return await DeploymentController(request).create_deployment()


@router.post("/api/projects/{project_id}/pipelines/{pipeline_id}/deployments")
async def create_project_deployment(request: Request, project_id: str, pipeline_id: str):
    return await DeploymentController(request).create_project_deployment(project_id, pipeline_id)


@router.get("/api/deployments")
async def list_deployments(request: Request):
    return await DeploymentController(request).list_deployments()


@router.get("/api/projects/{project_id}/deployments")
async def list_project_deployments(request: Request, project_id: str):
    return await DeploymentController(request).list_project_deployments(project_id)


@router.get("/api/projects/{project_id}/environments/{environment_id}/deployments")
async def list_environment_deployments(request: Request, project_id: str, environment_id: str):
    return await DeploymentController(request).list_environment_deployments(project_id, environment_id)


@router.get("/api/deployments/{deployment_id}")
async def get_deployment(request: Request, deployment_id: str):
    return await DeploymentController(request).get_deployment(deployment_id)


@router.get("/api/projects/{project_id}/deployments/{deployment_id}")
async def get_project_deployment(request: Request, project_id: str, deployment_id: str):
    return await DeploymentController(request).get_project_deployment(project_id, deployment_id)


@router.delete("/api/deployments/{deployment_id}")
async def delete_deployment(request: Request, deployment_id: str):
    return await DeploymentController(request).delete_deployment(deployment_id)


@router.delete("/api/projects/{project_id}/deployments/{deployment_id}")
async def delete_project_deployment(request: Request, project_id: str, deployment_id: str):
    return await DeploymentController(request).delete_project_deployment(project_id, deployment_id)


@router.get("/api/deployments/{deployment_id}/runs")
async def list_deployment_runs(request: Request, deployment_id: str):
    return await DeploymentController(request).list_deployment_runs(deployment_id)


@router.get("/api/projects/{project_id}/deployments/{deployment_id}/runs")
async def list_project_deployment_runs(request: Request, project_id: str, deployment_id: str):
    return await DeploymentController(request).list_project_deployment_runs(project_id, deployment_id)


@router.post("/api/public/trigger")
async def public_trigger(request: Request):
    return await DeploymentController(request).public_trigger()
