from typing import Any

from pydantic import BaseModel
from pydantic import ConfigDict


class AdminConfig(BaseModel):
    model_config = ConfigDict(from_attributes=True)


class EnvironmentConfigSection(AdminConfig):
    name: str
    settings: dict[str, Any]


class SmokeTestResult(AdminConfig):
    path: str
    name: str
    status_code: int | None = None
    response_time_ms: float
    passed: bool
    error: str | None = None


class SmokeTestReport(AdminConfig):
    run_at: str
    environment: str
    total: int
    passed: int
    failed: int
    duration_ms: float
    all_passed: bool
    results: list[SmokeTestResult]
