import datetime as dt

from fastapi import APIRouter
from fastapi import status
from sqlalchemy import Select
from sqlalchemy import func
from sqlalchemy import select
from sqlalchemy.orm import Session

from life import models
from life import schemas
from life.api.endpoints.auth import DbSession
from life.api.request_zone import RequestZone
from life.api.request_zone import today_in
from life.schemas.overview import BookSection
from life.schemas.overview import CountdownSection
from life.schemas.overview import EventSection
from life.schemas.overview import HabitSection
from life.schemas.overview import TaskSection
from life.services import habit_day
from life.services.event_scope import select_events
from life.services.row_limit import CappedRowLimit
from life.services.task_queue import in_queue_order
from life.services.task_queue import is_open

router = APIRouter()

# Rises only for a breaking reshape. v2 split `reading` into `books` and
# `articles`, v3 removed `priority` from task rows, v4 removed `issues`, v5
# removed `project_items`, and v6 removed `articles`, which the content library
# holds.
OVERVIEW_SCHEMA_VERSION = 6

# Each section's cap when the caller names none, so the document stays a glance.
DEFAULT_SECTION_LIMIT = 10


def capped(session: Session, query: Select, limit: int) -> tuple[list, int]:
    """The first `limit` rows of `query`, and how many it holds before the cap."""
    total = session.scalar(select(func.count()).select_from(query.order_by(None).subquery()))
    return list(session.scalars(query.limit(limit)).all()), total or 0


def book_section(session: Session, limit: int) -> BookSection:
    owned = select(models.Book).where(models.Book.ownership == 'owned').order_by(models.Book.priority.asc(), models.Book.id.asc())
    reading, _ = capped(session, owned.where(models.Book.progress == 'reading'), limit)
    next_up, next_up_total = capped(session, owned.where(models.Book.progress == 'unread'), limit)
    return BookSection(reading=reading, next_up=next_up, next_up_total=next_up_total)


@router.get('', response_model=schemas.Overview, status_code=status.HTTP_200_OK)
def read(session: DbSession, zone: RequestZone, limit: CappedRowLimit = DEFAULT_SECTION_LIMIT):
    """What is outstanding right now: open tasks, the day's habits, the books being read and what is
    next, and the countdowns and events ahead.

    Each section but habits is capped at `limit` and reports its count before the cap. Today is read in
    the request's zone, for the habits board, the countdowns and the events alike.
    """
    now = dt.datetime.now(dt.UTC)
    today = today_in(zone)
    tasks, task_total = capped(session, in_queue_order(is_open(select(models.Task))), limit)
    board = habit_day.board(session, today, zone)
    countdowns, countdown_total = capped(
        session,
        select(models.Countdown)
        .where(models.Countdown.due_date >= today)
        .order_by(models.Countdown.due_date.asc(), models.Countdown.id.asc()),
        limit,
    )
    events, event_total = capped(session, select_events('upcoming', zone), limit)
    return schemas.Overview(
        schema_version=OVERVIEW_SCHEMA_VERSION,
        generated_at=now,
        tasks=TaskSection(items=tasks, total=task_total),
        habits=HabitSection(
            due_today=board.due,
            completed_today=board.completed,
            current_total=board.current_total,
            checklists=board.checklists,
        ),
        books=book_section(session, limit),
        countdowns=CountdownSection(items=countdowns, total=countdown_total),
        events=EventSection(items=events, total=event_total),
        warnings=[],
    )
