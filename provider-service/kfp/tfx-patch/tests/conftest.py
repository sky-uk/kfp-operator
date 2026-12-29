"""Shared fixtures for the shim tests."""

import pytest

from tfx_kfp_v2_shim import _patches


@pytest.fixture(autouse=True)
def tensorflow_cannot_open_s3(monkeypatch: pytest.MonkeyPatch) -> None:
    """Make ``s3_shim_needed`` return True. Tests that need the real probe import it directly."""
    monkeypatch.setattr(_patches, "s3_shim_needed", lambda: True)


@pytest.fixture
def tensorflow_opens_s3(monkeypatch: pytest.MonkeyPatch) -> None:
    """Make ``s3_shim_needed`` return False."""
    monkeypatch.setattr(_patches, "s3_shim_needed", lambda: False)
