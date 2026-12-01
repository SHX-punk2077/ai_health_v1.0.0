"""调用 Go 后端内部知识接口。

Python 不直连 MySQL；所有写库动作由 Go 在事务内完成。
令牌只放在请求头，不写日志、不出现在异常文本里。
"""

from __future__ import annotations

import threading
from typing import Any, Iterable, Mapping

import httpx

from app.utils.errors import persist_failed

_INDEX_PREFIX = "/internal/v1/knowledge/index"
_MISSING_ACTIVE_CODE = 70005


class GoKnowledgeClient:
    def __init__(
        self,
        base_url: str,
        token: str,
        *,
        timeout_seconds: float = 30.0,
        transport: httpx.BaseTransport | None = None,
    ) -> None:
        self._base_url = base_url.rstrip("/")
        self._token = token
        self._timeout = timeout_seconds
        self._transport = transport
        self._client: httpx.Client | None = None
        self._client_lock = threading.Lock()

    # ---------- 连接复用 ----------

    def _connection(self) -> httpx.Client:
        """懒加载并复用同一个 httpx.Client。

        每次请求新建 Client 在 Windows 上要 ~570ms（代理/环境探测），
        复用后单次内部调用降到 ~2ms；httpx.Client 本身线程安全。
        """
        client = self._client
        if client is not None:
            return client
        with self._client_lock:
            if self._client is None:
                self._client = httpx.Client(
                    timeout=self._timeout,
                    transport=self._transport,
                    # 内部回调必须绕过系统代理：Windows 上常见的全局代理
                    # （如 127.0.0.1:7897）会把 127.0.0.1 的本地回调代理成 502，
                    # 导致检索侧误判 Go 不可用。trust_env=False 同时忽略
                    # HTTP_PROXY/HTTPS_PROXY/ALL_PROXY 与系统代理设置。
                    trust_env=False,
                )
            return self._client

    def close(self) -> None:
        with self._client_lock:
            if self._client is not None:
                self._client.close()
                self._client = None

    # ---------- 通用请求 ----------

    def _headers(self) -> dict[str, str]:
        return {
            "X-Internal-Token": self._token,
            "Content-Type": "application/json",
            "Accept": "application/json",
        }

    def _request(
        self,
        method: str,
        path: str,
        *,
        json_body: Mapping[str, Any] | None = None,
        params: Mapping[str, Any] | None = None,
        extra_ok_codes: Iterable[int] = (),
    ) -> dict[str, Any] | None:
        """调用内部接口并解包 {code,message,data}。

        code==0 返回 data；code 在 extra_ok_codes 中返回 None（调用方自行处理缺省语义）；
        其余一律转成 PersistFailed（HTTP 401/403、非 JSON、结构不合法同理）。
        """
        url = f"{self._base_url}{path}"
        try:
            response = self._connection().request(
                method, url, json=json_body, params=params, headers=self._headers()
            )
        except httpx.TimeoutException as exc:
            raise persist_failed("Go 后端请求超时") from exc
        except httpx.HTTPError as exc:
            raise persist_failed("无法连接 Go 后端", type(exc).__name__) from exc

        if response.status_code in (401, 403):
            raise persist_failed("Go 后端拒绝了 Sidecar 的内部令牌")
        try:
            body = response.json()
        except ValueError as exc:
            raise persist_failed(
                "Go 后端返回了非 JSON 响应", f"status={response.status_code}"
            ) from exc
        if not isinstance(body, dict):
            raise persist_failed("Go 后端响应结构不合法")

        code = body.get("code")
        if code in tuple(extra_ok_codes):
            return None
        if code != 0:
            message = str(body.get("message") or "知识库请求失败")
            raise persist_failed(message, f"go_code={code}")
        data = body.get("data")
        if not isinstance(data, dict):
            raise persist_failed("Go 后端响应缺少 data")
        return data

    # ---------- Step 2：文档导入 ----------

    def import_document(self, payload: dict[str, Any]) -> dict[str, Any]:
        data = self._request(
            "POST", "/internal/v1/knowledge/documents/import", json_body=payload
        )
        return data  # type: ignore[return-value]

    def get_document_status(self, doc_key: str) -> dict[str, Any]:
        data = self._request(
            "GET", "/internal/v1/knowledge/documents/status", params={"doc_key": doc_key}
        )
        return data  # type: ignore[return-value]

    # ---------- Step 3A：索引版本与构建切片 ----------

    def create_index_version(
        self, *, embedding_model: str, dimension: int, config: Mapping[str, Any]
    ) -> dict[str, Any]:
        data = self._request(
            "POST",
            f"{_INDEX_PREFIX}/versions",
            json_body={
                "scope": "public",
                "embeddingModel": embedding_model,
                "dimension": dimension,
                "config": dict(config),
            },
        )
        return data  # type: ignore[return-value]

    def list_build_chunks(
        self, *, scope: str, after_id: int, limit: int
    ) -> dict[str, Any]:
        params: dict[str, Any] = {"scope": scope, "limit": limit}
        if after_id:
            params["afterId"] = str(after_id)
        data = self._request("GET", f"{_INDEX_PREFIX}/chunks", params=params)
        return data  # type: ignore[return-value]

    def report_build_result(
        self,
        version_id: int,
        *,
        chunk_count: int,
        faiss_path: str,
        bm25_path: str,
        checksum: str,
    ) -> dict[str, Any]:
        data = self._request(
            "POST",
            f"{_INDEX_PREFIX}/versions/{version_id}/build-result",
            json_body={
                "chunkCount": chunk_count,
                "faissPath": faiss_path,
                "bm25Path": bm25_path,
                "checksum": checksum,
            },
        )
        return data  # type: ignore[return-value]

    def activate_index_version(self, version_id: int) -> dict[str, Any]:
        data = self._request("POST", f"{_INDEX_PREFIX}/versions/{version_id}/activate")
        return data  # type: ignore[return-value]

    def fail_index_version(self, version_id: int) -> dict[str, Any]:
        data = self._request("POST", f"{_INDEX_PREFIX}/versions/{version_id}/fail")
        return data  # type: ignore[return-value]

    def get_active_index_version(self, scope: str) -> dict[str, Any] | None:
        """无 active 索引时 Go 返回 70005，这里折算成 None。"""
        return self._request(
            "GET",
            f"{_INDEX_PREFIX}/versions/active",
            params={"scope": scope},
            extra_ok_codes=(_MISSING_ACTIVE_CODE,),
        )

    def validate_chunks(
        self, *, scope: str, refs: list[dict[str, Any]]
    ) -> dict[str, Any]:
        data = self._request(
            "POST",
            f"{_INDEX_PREFIX}/chunks/validate",
            json_body={"scope": scope, "chunks": refs},
        )
        return data  # type: ignore[return-value]
