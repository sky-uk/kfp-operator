"""Shared fixtures for the shim tests."""

import pytest

from tfx_kfp_v2_shim._patches import S3_ENV_VAR


@pytest.fixture(autouse=True)
def s3_disabled_by_default(monkeypatch: pytest.MonkeyPatch) -> None:
    """Start every test with the S3 patches off, whatever the caller's environment sets."""
    monkeypatch.delenv(S3_ENV_VAR, raising=False)
