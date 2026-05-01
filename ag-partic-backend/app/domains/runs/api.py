from fastapi import APIRouter, Request

from .controller import RunController


router = APIRouter()


@router.post("/api/execute")
async def execute(request: Request):
    return await RunController(request).execute()


@router.post("/api/projects/{project_id}/pipelines/{pipeline_id}/execute")
async def execute_project_pipeline(request: Request, project_id: str, pipeline_id: str):
    return await RunController(request).execute_project_pipeline(project_id, pipeline_id)


@router.get("/api/runs/{run_id}")
async def get_run(request: Request, run_id: str):
    return await RunController(request).get_run(run_id)


@router.get("/api/projects/{project_id}/runs")
async def list_project_runs(request: Request, project_id: str):
    return await RunController(request).list_project_runs(project_id)


@router.get("/api/projects/{project_id}/runs/{run_id}")
async def get_project_run(request: Request, project_id: str, run_id: str):
    return await RunController(request).get_project_run(project_id, run_id)


@router.get("/api/projects/{project_id}/environments/{environment_id}/runs")
async def list_environment_runs(request: Request, project_id: str, environment_id: str):
    return await RunController(request).list_environment_runs(project_id, environment_id)


@router.post("/api/internal/runs/{run_id}/started")
async def worker_started(request: Request, run_id: str):
    return await RunController(request).worker_started(run_id)


@router.post("/api/internal/runs/{run_id}/completed")
async def worker_completed(request: Request, run_id: str):
    return await RunController(request).worker_completed(run_id)


@router.post("/api/internal/runs/{run_id}/failed")
async def worker_failed(request: Request, run_id: str):
    return await RunController(request).worker_failed(run_id)


@router.post("/api/internal/runs/{run_id}/klaviyo-total")
async def worker_klaviyo_total(request: Request, run_id: str):
    return await RunController(request).worker_klaviyo_total(run_id)


@router.post("/api/internal/runs/{run_id}/progress")
async def worker_progress(request: Request, run_id: str):
    return await RunController(request).worker_progress(run_id)
