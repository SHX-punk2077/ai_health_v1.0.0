"""Go 客户端测试：只用 httpx.MockTransport，不连接真实后端。"""

from __future__ import annotations

import httpx
import pytest

from app.clients.go_client import GoKnowledgeClient
from app.utils.errors import RagError


def _client(handler) -> GoKnowledgeClient:
    return GoKnowledgeClient(
        "http://go.test",
        "internal-token",
        timeout_seconds=1,
        transport=httpx.MockTransport(handler),
    )


def test_import_success_returns_data_and_sends_token() -> None:
    seen: dict[str, str] = {}

    def handler(request: httpx.Request) -> httpx.Response:
        seen["token"] = request.headers.get("X-Internal-Token", "")
        seen["path"] = request.url.path
        return httpx.Response(200, json={"code": 0, "data": {"documentId": "7"}})

    data = _client(handler).import_document({"docKey": "a"})
    assert data == {"documentId": "7"}
    assert seen["token"] == "internal-token"
    assert seen["path"] == "/internal/v1/knowledge/documents/import"


def test_import_business_error_becomes_persist_failed() -> None:
    def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(200, json={"code": 70001, "message": "非法参数"})

    with pytest.raises(RagError) as exc_info:
        _client(handler).import_document({"docKey": "a"})
    assert exc_info.value.code == "PERSIST_FAILED"
    assert exc_info.value.http_status == 502
    assert "非法参数" in exc_info.value.message


def test_import_auth_rejection_becomes_persist_failed() -> None:
    def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(401, json={"code": 20001})

    with pytest.raises(RagError) as exc_info:
        _client(handler).import_document({"docKey": "a"})
    assert exc_info.value.code == "PERSIST_FAILED"


def test_import_timeout_becomes_persist_failed() -> None:
    def handler(_: httpx.Request) -> httpx.Response:
        raise httpx.TimeoutException("timeout")

    with pytest.raises(RagError) as exc_info:
        _client(handler).import_document({"docKey": "a"})
    assert exc_info.value.code == "PERSIST_FAILED"


def test_import_non_json_or_missing_data_rejected() -> None:
    def non_json(_: httpx.Request) -> httpx.Response:
        return httpx.Response(200, text="<html>")

    with pytest.raises(RagError) as exc_info:
        _client(non_json).import_document({"docKey": "a"})
    assert exc_info.value.code == "PERSIST_FAILED"

    def missing_data(_: httpx.Request) -> httpx.Response:
        return httpx.Response(200, json={"code": 0})

    with pytest.raises(RagError) as exc_info:
        _client(missing_data).import_document({"docKey": "a"})
    assert exc_info.value.code == "PERSIST_FAILED"
