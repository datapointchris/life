from typing import TYPE_CHECKING

from sqlalchemy import Boolean
from sqlalchemy import CheckConstraint
from sqlalchemy import ForeignKey
from sqlalchemy import Identity
from sqlalchemy import Integer
from sqlalchemy import Text
from sqlalchemy.orm import Mapped
from sqlalchemy.orm import mapped_column
from sqlalchemy.orm import relationship

from life.database.base import Base

if TYPE_CHECKING:
    from life.models.habitcategory import HabitCategory


class Habit(Base):
    __tablename__ = 'habits'
    __table_args__ = (
        CheckConstraint('minutes IS NULL OR minutes >= 1', name='minutes_positive'),
        {'schema': 'habits'},
    )
    id: Mapped[int] = mapped_column(Integer, Identity(always=True), primary_key=True)
    name: Mapped[str] = mapped_column(Text, nullable=False)
    category_id: Mapped[int] = mapped_column(Integer, ForeignKey('habits.categories.id'), nullable=False)
    category: Mapped[HabitCategory] = relationship('HabitCategory', back_populates='habits')
    is_current: Mapped[bool] = mapped_column(Boolean)
    # How long one day's doing of the habit takes, as the person reckons it.
    minutes: Mapped[int | None] = mapped_column(Integer, nullable=True)

    def __repr__(self):
        return f'Habit(name={self.name!r}, category_id={self.category_id!r}, is_current={self.is_current!r}, minutes={self.minutes!r})'
