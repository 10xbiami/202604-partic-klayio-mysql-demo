from fastapi import APIRouter

from ..domains.auth.api import router as auth_router
from ..domains.connections.api import router as connections_router
from ..domains.deployments.api import router as deployments_router
from ..domains.health.api import router as health_router
from ..domains.klaviyo.api import router as klaviyo_router
from ..domains.projects.api import router as projects_router
from ..domains.runs.api import router as runs_router
from ..domains.workspaces.api import router as workspaces_router


router = APIRouter()
router.include_router(health_router)
router.include_router(auth_router)
router.include_router(workspaces_router)
router.include_router(projects_router)
router.include_router(connections_router)
router.include_router(klaviyo_router)
router.include_router(runs_router)
router.include_router(deployments_router)
