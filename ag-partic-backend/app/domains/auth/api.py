from fastapi import APIRouter, Request

from .controller import AuthController


router = APIRouter()


@router.post("/api/users")
async def create_user(request: Request):
    return await AuthController(request).create_user()


@router.post("/api/login")
async def login(request: Request):
    return await AuthController(request).login()


@router.post("/api/logout")
async def logout(request: Request):
    return await AuthController(request).logout()
