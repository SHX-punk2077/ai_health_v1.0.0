"""HTTP 接口测试：认证、限额、格式、参数与成功路径（Go 用假客户端）。"""

from __future__ import annotations

from fastapi.testclient import TestClient

from app.config import Settings
from app.main import create_app

TOKEN = "test-internal-token"
HEADERS = {"X-Internal-Token": TOKEN}


class _FakeClient:
    def __init__(self) -> None:
        self.payload: dict[str, object] | None = None

    def import_document(self, payload: dict[str, object]) -> dict[str, object]:
        self.payload = payload
        return {
            "documentId": "101",
            "version": 1,
            "createdNewVersion": True,
            "chunkCount": len(payload["chunks"]),  # type: ignore[arg-type]
        }


def _app(max_file_bytes: int = 10 * 1024 * 1024) -> tuple[TestClient, _FakeClient]:
    fake = _FakeClient()
    settings = Settings(
        internal_token=TOKEN,
        max_file_bytes=max_file_bytes,
        chunk_max_chars=300,
        chunk_overlap_chars=40,
    )
    return TestClient(create_app(settings, client=fake)), fake


def _form() -> dict[str, str]:
    return {
        "doc_key": "who-hypertension-2024",
        "title": "高血压健康科普",
        "category": "慢性病",
        "source_name": "WHO",
        "source_url": "https://www.who.int/health-topics/hypertension",
        "publisher": "World Health Organization",
        "license": "CC BY-NC-SA 3.0 IGO",
        "language": "zh-CN",
        "published_at": "2024-05-01",
    }


def test_health_is_public_and_reports_version() -> None:
    client, _ = _app()
    response = client.get("/health")
    assert response.status_code == 200
    body = response.json()
    assert body["status"] == "ok"
    assert body["service"] == "ai-health-rag-sidecar"
    assert body["python"].startswith("3.")


def test_internal_endpoints_require_token() -> None:
    client, _ = _app()
    for path in (
        "/internal/v1/documents/parse",
        "/internal/v1/documents/chunk",
        "/internal/v1/documents/process",
    ):
        response = client.post(path, files={"file": ("a.txt", b"text", "text/plain")})
        assert response.status_code == 401, path
        assert response.json()["code"] == "AUTH_FAILED"


def test_internal_endpoints_reject_wrong_token_and_empty_config() -> None:
    client, _ = _app()
    response = client.post(
        "/internal/v1/documents/parse",
        files={"file": ("a.txt", b"text", "text/plain")},
        headers={"X-Internal-Token": "wrong"},
    )
    assert response.status_code == 401

    unconfigured = TestClient(create_app(Settings(internal_token=""), client=_FakeClient()))
    response = unconfigured.post(
        "/internal/v1/documents/parse",
        files={"file": ("a.txt", b"text", "text/plain")},
        headers=HEADERS,
    )
    assert response.status_code == 401


def test_parse_success_returns_preview_without_path() -> None:
    client, _ = _app()
    response = client.post(
        "/internal/v1/documents/parse",
        files={"file": ("guide.md", "# 标题\n\n正文 500 mg。".encode(), "text/markdown")},
        headers=HEADERS,
    )
    assert response.status_code == 200
    body = response.json()
    assert body["format"] == "md"
    assert body["blockCount"] == 1
    assert body["textPreview"].startswith("# 标题")
    assert "guide.md" not in str(body)


def test_chunk_success_returns_metadata_and_preview_cap() -> None:
    client, _ = _app()
    data = ("高血压患者应低盐饮食。" * 120).encode()
    response = client.post(
        "/internal/v1/documents/chunk",
        files={"file": ("guide.txt", data, "text/plain")},
        headers=HEADERS,
    )
    assert response.status_code == 200
    body = response.json()
    assert body["format"] == "txt"
    assert body["chunkCount"] >= 3
    assert body["maxChars"] == 300
    assert len(body["chunks"]) <= 10
    assert len(body["chunks"][0]["contentHash"]) == 64


def test_parse_rejects_unsupported_format_and_empty_file() -> None:
    client, _ = _app()
    response = client.post(
        "/internal/v1/documents/parse",
        files={"file": ("a.docx", b"PK", "application/octet-stream")},
        headers=HEADERS,
    )
    assert response.status_code == 415
    assert response.json()["code"] == "UNSUPPORTED_FORMAT"

    response = client.post(
        "/internal/v1/documents/parse",
        files={"file": ("a.txt", b"", "text/plain")},
        headers=HEADERS,
    )
    assert response.status_code == 422
    assert response.json()["code"] == "EMPTY_FILE"


def test_parse_rejects_oversized_file() -> None:
    client, _ = _app(max_file_bytes=1024)
    response = client.post(
        "/internal/v1/documents/parse",
        files={"file": ("a.txt", b"a" * 2000, "text/plain")},
        headers=HEADERS,
    )
    assert response.status_code == 413
    assert response.json()["code"] == "FILE_TOO_LARGE"


def test_process_persists_through_fake_go_and_returns_versions() -> None:
    client, fake = _app()
    data = ("# 高血压\n\n" + "每日食盐不超过 5 g。" * 60).encode()
    response = client.post(
        "/internal/v1/documents/process",
        files={"file": ("guide.md", data, "text/markdown")},
        data=_form(),
        headers=HEADERS,
    )
    assert response.status_code == 200
    body = response.json()
    assert body["documentKey"] == "who-hypertension-2024"
    assert body["documentId"] == "101"
    assert body["version"] == 1
    assert body["createdNewVersion"] is True
    assert body["chunkCount"] == len(fake.payload["chunks"])  # type: ignore[index]
    assert fake.payload["contentHash"] == body["cleanContentHash"]
    assert fake.payload["sourceType"] == "md"
    assert body["tokenCountMethod"] == "chars-estimate"


def test_process_rejects_invalid_metadata_before_go_call() -> None:
    client, fake = _app()
    form = _form()
    form["source_url"] = "ftp://example.com/a"
    response = client.post(
        "/internal/v1/documents/process",
        files={"file": ("a.txt", "正文。".encode(), "text/plain")},
        data=form,
        headers=HEADERS,
    )
    assert response.status_code == 400
    assert response.json()["code"] == "INVALID_PARAM"
    assert fake.payload is None


def test_process_requires_all_form_fields() -> None:
    client, _ = _app()
    response = client.post(
        "/internal/v1/documents/process",
        files={"file": ("a.txt", "正文。".encode(), "text/plain")},
        data={"doc_key": "only-key"},
        headers=HEADERS,
    )
    # 缺少 multipart 表单字段由框架返回 422，不会进入业务逻辑
    assert response.status_code == 422


def test_docs_and_openapi_are_disabled() -> None:
    client, _ = _app()
    assert client.get("/docs").status_code == 404
    assert client.get("/openapi.json").status_code == 404
