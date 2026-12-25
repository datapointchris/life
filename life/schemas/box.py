from pydantic import BaseModel
from pydantic import ConfigDict

from life import models
from life.schemas.boxitem import BoxItem
from life.schemas.partial_update import PartialUpdate


class BoxConfig(BaseModel):
    model_config = ConfigDict(from_attributes=True)


class BoxCreate(BoxConfig):
    """A new box. Its essential, warm and liquid marks follow its items, so no request sets them."""

    name: str
    number: int
    size: str


class Box(BoxConfig):
    id: int
    number: int | None
    name: str
    size: str
    essential: bool
    warm: bool
    liquid: bool
    items: list[BoxItem]

    @property
    def item_count(self):
        return len(self.items)


class BoxUpdate(BoxConfig, PartialUpdate):
    updates = models.Box

    name: str | None = None
    number: int | None = None
    size: str | None = None


class BoxVocabulary(BaseModel):
    """Every size a box accepts, read from the lookup table its column references."""

    size: list[str]
