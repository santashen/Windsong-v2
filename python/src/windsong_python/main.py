import os
from uuid import uuid4

import structlog
import uvicorn
from fastapi import FastAPI, Request
from starlette.middleware.base import RequestResponseEndpoint
from starlette.responses import Response

from windsong_python.api.photo_metadata import router as photo_metadata_router
from windsong_python.api.slides import router as slides_router

structlog.configure(
    processors=[
        structlog.contextvars.merge_contextvars,
        structlog.processors.add_log_level,
        structlog.processors.TimeStamper(fmt="iso", utc=True),
        structlog.processors.JSONRenderer()
        if os.getenv("ENV") == "production"
        else structlog.dev.ConsoleRenderer(),
    ]
)

app = FastAPI(title="Windsong Python Services", version="0.1.0")
app.include_router(photo_metadata_router, prefix="/api")
app.include_router(slides_router, prefix="/api")


@app.middleware("http")
async def bind_request_id(request: Request, call_next: RequestResponseEndpoint) -> Response:
    request_id = request.headers.get("X-Request-ID") or uuid4().hex
    with structlog.contextvars.bound_contextvars(request_id=request_id):
        return await call_next(request)


@app.get("/health")
async def health() -> dict[str, str]:
    return {"status": "ok", "service": "python"}


def run() -> None:
    uvicorn.run("windsong_python.main:app", host="0.0.0.0", port=8000)
