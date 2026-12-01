"""配置与 Hash 工具测试。"""

from __future__ import annotations

import pytest

from app.config import SecretConfigError, Settings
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


# ---------- P2-10-R6-D：敏感配置 _FILE 注入 ----------


def _write_secret(tmp_path, name: str, content: str):
    path = tmp_path / name
    path.write_text(content, encoding="utf-8")
    return str(path)


def test_secret_from_file(tmp_path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("RAG_INTERNAL_TOKEN", raising=False)
    monkeypatch.setenv(
        "RAG_INTERNAL_TOKEN_FILE", _write_secret(tmp_path, "rag", "synthetic-rag-token\n")
    )
    monkeypatch.setenv(
        "RAG_GO_INTERNAL_TOKEN_FILE", _write_secret(tmp_path, "go", "synthetic-go-token\n")
    )
    settings = Settings.from_env()
    assert settings.internal_token == "synthetic-rag-token"
    assert settings.go_internal_token == "synthetic-go-token"


def test_secret_file_missing_fails_closed(tmp_path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("RAG_INTERNAL_TOKEN", raising=False)
    monkeypatch.setenv("RAG_INTERNAL_TOKEN_FILE", str(tmp_path / "missing"))
    with pytest.raises(SecretConfigError) as exc:
        Settings.from_env()
    assert "密钥文件不存在" in str(exc.value)
    assert "synthetic" not in str(exc.value)


def test_secret_file_missing_does_not_fall_back_to_env(
    tmp_path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setenv("RAG_INTERNAL_TOKEN", "synthetic-env-token")
    monkeypatch.setenv("RAG_INTERNAL_TOKEN_FILE", str(tmp_path / "missing"))
    with pytest.raises(SecretConfigError) as exc:
        Settings.from_env()
    # 两者并存时按冲突处理，绝不静默选中任意一个。
    assert "不能同时设置" in str(exc.value)
    assert "synthetic-env-token" not in str(exc.value)


@pytest.mark.parametrize("content", ["", "\n", "   \r\n"])
def test_secret_file_empty_fails_closed(
    tmp_path, monkeypatch: pytest.MonkeyPatch, content: str
) -> None:
    monkeypatch.delenv("RAG_INTERNAL_TOKEN", raising=False)
    monkeypatch.setenv(
        "RAG_INTERNAL_TOKEN_FILE", _write_secret(tmp_path, "empty", content)
    )
    with pytest.raises(SecretConfigError) as exc:
        Settings.from_env()
    assert "内容为空" in str(exc.value)


def test_secret_file_is_directory_fails_closed(tmp_path, monkeypatch: pytest.MonkeyPatch) -> None:
    (tmp_path / "dir").mkdir()
    monkeypatch.delenv("RAG_INTERNAL_TOKEN", raising=False)
    monkeypatch.setenv("RAG_INTERNAL_TOKEN_FILE", str(tmp_path / "dir"))
    with pytest.raises(SecretConfigError) as exc:
        Settings.from_env()
    assert "目录" in str(exc.value)


def test_env_only_still_supported(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("RAG_INTERNAL_TOKEN_FILE", raising=False)
    monkeypatch.delenv("RAG_GO_INTERNAL_TOKEN_FILE", raising=False)
    monkeypatch.setenv("RAG_INTERNAL_TOKEN", "legacy-env-token")
    settings = Settings.from_env()
    assert settings.internal_token == "legacy-env-token"


def test_secret_file_too_large_fails_closed(tmp_path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("RAG_INTERNAL_TOKEN", raising=False)
    monkeypatch.setenv(
        "RAG_INTERNAL_TOKEN_FILE",
        _write_secret(tmp_path, "big", "A" * (64 * 1024 + 1)),
    )
    with pytest.raises(SecretConfigError) as exc:
        Settings.from_env()
    assert "过大" in str(exc.value)


def test_hash_helpers() -> None:
    assert sha256_hex("abc") == sha256_bytes_hex(b"abc")
    assert len(sha256_hex("健康")) == 64
    assert is_sha256_hex(sha256_hex("x"))
    assert not is_sha256_hex("ABC")
    assert not is_sha256_hex("z" * 64)
