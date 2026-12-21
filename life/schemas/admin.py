from typing import Any

from pydantic import BaseModel
from pydantic import ConfigDict


class AdminConfig(BaseModel):
    model_config = ConfigDict(from_attributes=True)


class EnvironmentConfigSection(AdminConfig):
    name: str
    settings: dict[str, Any]
