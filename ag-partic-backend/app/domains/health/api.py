from fastapi import APIRouter


router = APIRouter()


@router.get("/")
async def root():
    return {"service": "ag-partic-backend", "api": "/api", "temporal_ui": "/temporal/"}


@router.get("/health")
async def health():
    return {"status": "ok"}
