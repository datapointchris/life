import datetime as dt
from typing import Any

from pydantic import BaseModel
from pydantic import ConfigDict


class User(BaseModel):
    model_config = ConfigDict(from_attributes=True)

    id: int
    name: str
    email: str
    created_on: dt.datetime
    preferences: Any
