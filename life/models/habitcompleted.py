import datetime as dt
from typing import TYPE_CHECKING

from sqlalchemy import Date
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


class HabitCompleted(Base):
    """A completion is a historical fact, not a view of the habit.

    Name and category are denormalized on purpose: the record stays true after
    the habit is renamed or deleted. habit_id sits alongside them so a live habit
    can be identified without matching strings — nullable, because the habit it
    named may no longer exist.
    """

    __table_args__ = {'schema': 'habits'}
    __tablename__ = 'completed'
    id: Mapped[int] = mapped_column(Integer, Identity(always=True), primary_key=True)
    habit_id: Mapped[int | None] = mapped_column(Integer, ForeignKey('habits.habits.id', ondelete='SET NULL'), nullable=True, index=True)
    name: Mapped[str] = mapped_column(Text, nullable=False)
    category_id: Mapped[int] = mapped_column(Integer, ForeignKey('habits.categories.id'), nullable=False)
    category: Mapped[HabitCategory] = relationship('HabitCategory', back_populates='completed_habits')
    # `complete_date` is the API's field name. Giving the column the same name is a
    # rename, which takes two deploys (docs/database-migrations.md).
    complete_date: Mapped[dt.date] = mapped_column('completion_date', Date, nullable=False)

    def __repr__(self):
        return f'HabitCompleted(habit_id={self.habit_id!r}, name={self.name!r}, complete_date={self.complete_date!r})'
