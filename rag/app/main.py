"""FastAPI 应用入口：uvicorn app.main:app --host 127.0.0.1 --port 18082"""

from __future__ import annotations

import logging

from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse

from app import __version__
from app.api.routes import router
from app.clients.go_client import GoKnowledgeClient
from app.config import Settings
from app.rerank.service import RerankService, get_rerank_service
from app.services.index_service import IndexService
from app.utils.errors import RagError

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s %(levelname)s %(name)s %(message)s",
)
logger = logging.getLogger(__name__)


def create_app(
    settings: Settings | None = None,
    client: GoKnowledgeClient | None = None,
    index_service: IndexService | None = None,
    rerank_service: RerankService | None = None,
) -> FastAPI:
    settings = settings or Settings.from_env()
    if not settings.internal_token:
        logger.warning("RAG_INTERNAL_TOKEN 为空：内部接口将拒绝所有请求")

    app = FastAPI(
        title="AI Health RAG Sidecar",
        version=__version__,
        docs_url=None,
        redoc_url=None,
        openapi_url=None,
    )
    app.state.settings = settings
    app.state.go_client = client or GoKnowledgeClient(
        settings.go_base_url,
        settings.effective_go_token,
        timeout_seconds=settings.go_timeout_seconds,
    )
    app.state.index_service = index_service or IndexService(
        settings, app.state.go_client
    )
    # Rerank 模型懒加载：加载失败不影响 Sidecar 启动，只把状态置为 failed
    app.state.rerank_service = rerank_service or get_rerank_service(settings)
    if settings.rerank_preload:
        app.state.rerank_service.preload_async()

    @app.exception_handler(RagError)
    async def handle_rag_error(_: Request, exc: RagError) -> JSONResponse:
        payload: dict[str, object] = {"code": exc.code, "message": exc.message}
        if exc.detail:
            payload["detail"] = exc.detail
        return JSONResponse(status_code=exc.http_status, content=payload)

    @app.exception_handler(Exception)
    async def handle_unexpected(_: Request, exc: Exception) -> JSONResponse:
        logger.exception("unexpected error: %s", type(exc).__name__)
        return JSONResponse(
            status_code=500, content={"code": "INTERNAL_ERROR", "message": "服务内部错误"}
        )

    app.include_router(router)
    return app


app = create_app()
