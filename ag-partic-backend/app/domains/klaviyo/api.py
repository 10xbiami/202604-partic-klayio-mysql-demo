from fastapi import APIRouter, Request

from .controller import KlaviyoController


router = APIRouter()


@router.post("/api/klaviyo/connect")
async def connect_klaviyo(request: Request):
    return await KlaviyoController(request).connect()


@router.post("/api/projects/{project_id}/environments/{environment_id}/klaviyo/connect")
async def connect_klaviyo_environment(request: Request, project_id: str, environment_id: str):
    return await KlaviyoController(request).connect_environment(project_id, environment_id)


@router.post("/api/klaviyo/oauth/start")
async def start_klaviyo_oauth(request: Request):
    return await KlaviyoController(request).oauth_start()


@router.post("/api/projects/{project_id}/environments/{environment_id}/klaviyo/oauth/start")
async def start_klaviyo_oauth_environment(request: Request, project_id: str, environment_id: str):
    return await KlaviyoController(request).oauth_start_environment(project_id, environment_id)


@router.get("/api/klaviyo/oauth/callback")
async def klaviyo_oauth_callback(request: Request):
    return await KlaviyoController(request).oauth_callback()
