"""配置与 Hash 工具测试。"""

from __future__ import annotations

import pytest

from app.config import Settings
from app.utils.hashing import is_sha256_hex, sha256_bytes_hex, sha256_hex


def test_settings_defaults_are_valid() -> None:
    settings = Settings()
    assert settings.chunk_max_chars == 700
    assert settings.chunk_overlap_chars == 80
    assert settings.effective_go_token == ""


def test_settings_rejects_invalid_chunk_params() -> None:
    with pytest.raises(ValueError):
        Settings(chunk_max_chars=100)
    with pytest.raises(ValueError):
        Settings(chunk_max_chars=500, chunk_overlap_chars=400)


def test_settings_from_env(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("RAG_INTERNAL_TOKEN", "tok")
    monkeypatch.setenv("RAG_GO_INTERNAL_TOKEN", "go-tok")
    monkeypatch.setenv("RAG_CHUNK_MAX_CHARS", "500")
    monkeypatch.setenv("RAG_CHUNK_OVERLAP_CHARS", "50")
    monkeypatch.setenv("RAG_GO_TIMEOUT_SECONDS", "12.5")
    settings = Settings.from_env()
    assert settings.internal_token == "tok"
    assert settings.effective_go_token == "go-tok"
    assert settings.chunk_max_chars == 500
    assert settings.chunk_overlap_chars == 50
    assert settings.go_timeout_seconds == 12.5


def test_hash_helpers() -> None:
    assert sha256_hex("abc") == sha256_bytes_hex(b"abc")
    assert len(sha256_hex("健康")) == 64
    assert is_sha256_hex(sha256_hex("x"))
    assert not is_sha256_hex("ABC")
    assert not is_sha256_hex("z" * 64)
