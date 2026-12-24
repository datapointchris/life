"""The overview: what is outstanding right now across life's apps, one section per lane.

`life overview --json` prints it, and a service drawing the same lanes reads it.
A section capped by the request's `limit` reports its count before the cap.
"""

import datetime as dt

from pydantic import BaseModel
from pydantic import ConfigDict

from life.schemas.article import Article
from life.schemas.book import Book
from life.schemas.countdown import Countdown
from life.schemas.event import Event
from life.schemas.habit import Habit
from life.schemas.habitchecklist import HabitChecklist
from life.schemas.habitcompleted import HabitCompleted
from life.schemas.task import Task


class OverviewSection(BaseModel):
    model_config = ConfigDict(from_attributes=True)


class TaskSection(OverviewSection):
    items: list[Task]
    total: int


class HabitSection(OverviewSection):
    """The day's whole board. A cap would hide a habit still owed, and `current_total` would disagree with the lists."""

    due_today: list[Habit]
    completed_today: list[HabitCompleted]
    current_total: int
    checklists: list[HabitChecklist]


class BookSection(OverviewSection):
    reading: list[Book]
    next_up: list[Book]
    next_up_total: int


class ArticleSection(OverviewSection):
    """`current` is the one being read, and `unread` the queue behind it, oldest saved first.

    An unread count only climbs, so it cannot say whether the pile is being read.
    `last_read_at` and `read_last_30_days` say that, and the window is in the
    field's name so a change to it removes the field a reader labels.
    """

    current: Article | None
    unread: list[Article]
    unread_total: int
    last_read_at: dt.datetime | None
    read_last_30_days: int


class CountdownSection(OverviewSection):
    items: list[Countdown]
    total: int


class EventSection(OverviewSection):
    items: list[Event]
    total: int


class OverviewWarning(BaseModel):
    section: str
    message: str


class Overview(BaseModel):
    """`schema_version` rises only for a breaking reshape, because readers take a new field as it comes."""

    schema_version: int
    generated_at: dt.datetime
    tasks: TaskSection
    habits: HabitSection
    books: BookSection
    articles: ArticleSection
    countdowns: CountdownSection
    events: EventSection
    # A reader at schema 5 marks a lane degraded from a warning keyed by its
    # section. The API composes every section in one session, so a failed read
    # fails the request and this stays empty.
    warnings: list[OverviewWarning]
