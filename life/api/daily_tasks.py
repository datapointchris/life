"""The two daily tasks: autotasks and autofun, each a recurring kind in the queue at 01:00 on the person's clock.

The queue's tick queues one row per day for each, and its worker runs the row
like any other job. Each handler writes through the queue's session and never
commits. The queue commits its writes with the row's `done`, and rolls them back
when the claim was lost, so a run that another worker took over leaves nothing.

A failed run stays failed until Run now on the scheduler page, as one a day
always did, so each kind's `max_failures` is 1.
"""

import datetime as dt
import random
from collections import defaultdict

import structlog
from sqlalchemy import select
from sqlalchemy.orm import Session

from life import models
from life.config import get_settings
from life.person import PersonMissing
from life.person import person_calendar_zone
from life.person import the_person
from life.services.task_queue import new_task

logger = structlog.get_logger()

AUTOTASKS = 'autotasks'
AUTOFUN = 'autofun'
DAILY_AT = dt.time(1, 0)
# Both read and write life's database alone and call no outside service, so a run takes seconds.
DAILY_TASK_DEADLINE = dt.timedelta(minutes=5)


def open_copy_limit(autotask: models.AutoTask) -> int:
    match autotask.anchor:
        case 'completion':
            return 1
        case 'calendar':
            return autotask.max_concurrent
        case _:
            raise ValueError(f'Unknown autotask anchor: {autotask.anchor}')


def run_autotasks(session: Session, job: models.Job) -> None:
    """Add a copy of every autotask that is due today and under its open-copy limit."""
    # Read on every run, so a zone changed in settings applies from the next one.
    zone = person_calendar_zone(session, get_settings())
    today = dt.datetime.now(zone).date()
    open_copies: dict[int, int] = defaultdict(int)
    last_closed_at: dict[int, dt.datetime] = {}
    copies = session.scalars(select(models.Task).where(models.Task.autotask_id.is_not(None))).all()
    for task in copies:
        template_id = task.autotask_id
        if template_id is None:
            continue
        closed_at = task.complete_date or task.drop_date
        if closed_at is None:
            open_copies[template_id] += 1
        elif template_id not in last_closed_at or closed_at > last_closed_at[template_id]:
            last_closed_at[template_id] = closed_at
    for autotask in session.scalars(select(models.AutoTask)).all():
        if not autotask.is_due_on(today, zone, last_closed_at=last_closed_at.get(autotask.id)):
            continue
        concurrent = open_copies[autotask.id]
        limit = open_copy_limit(autotask)
        if concurrent >= limit:
            logger.info('autotask_skipped_open_copies', autotask_name=autotask.name, concurrent=concurrent, limit=limit)
            continue
        session.add(
            new_task(
                session,
                name=autotask.name,
                category=autotask.category,
                notes=autotask.notes,
                window_days=autotask.window_days,
                autotask_id=autotask.id,
            )
        )
        autotask.last_run_date = dt.datetime.now(dt.UTC)
        autotask.run_count += 1
        logger.info('autotask_ran', autotask_name=autotask.name, anchor=autotask.anchor)


def run_autofun(session: Session, job: models.Job) -> None:
    """Sync autofun active tasks then fill open slots from the fun list.

    Each run:
    1. For each active junction record, check if the linked task was completed
       or deleted; update the fun item accordingly and free the slot.
    2. While open slots remain (active < max_concurrent), pick a random
       available fun item and create a task for it.

    Its pause is the queue's, in `job_kinds_paused`, so a paused autofun is never queued.
    """
    settings = get_settings()
    try:
        person = the_person(session, settings)
    except PersonMissing:
        logger.warning('autofun_no_person', person_email=settings.auth.person_email)
        return

    max_concurrent: int = person.get_preference('autofun.max_concurrent')
    task_window_days: int = person.get_preference('autofun.task_window_days')

    # Step 1: clean up completed, dropped or deleted tasks
    active_records = list(session.scalars(select(models.AutoFunActiveTask)).all())
    for record in active_records:
        task = session.get(models.Task, record.task_id)
        if task is None:
            # Task was deleted — free the slot, item stays available
            session.delete(record)
            logger.info('autofun_task_deleted', fun_item_id=record.fun_item_id)
        elif task.drop_date is not None:
            # Task was dropped — free the slot, item stays available
            session.delete(record)
            logger.info('autofun_task_dropped', fun_item_id=record.fun_item_id)
        elif task.complete_date is not None:
            # Task was completed — mark the fun item done permanently
            fun_item = session.get(models.AutoFun, record.fun_item_id)
            if fun_item:
                fun_item.is_completed = True
                fun_item.completed_date = dt.datetime.now(dt.UTC)
            session.delete(record)
            logger.info('autofun_item_completed', fun_item_id=record.fun_item_id)

    session.flush()

    # Step 2: fill open slots
    remaining_active = list(session.scalars(select(models.AutoFunActiveTask)).all())
    active_item_ids = {r.fun_item_id for r in remaining_active}
    active_count = len(remaining_active)
    available = [
        item
        for item in session.scalars(select(models.AutoFun).where(models.AutoFun.is_completed.is_(False))).all()
        if item.id not in active_item_ids
    ]

    while active_count < max_concurrent and available:
        chosen = random.choice(available)
        available.remove(chosen)
        task = new_task(
            session,
            name=chosen.name,
            notes=chosen.notes,
            category='Personal',
            window_days=task_window_days,
        )
        session.add(task)
        session.flush()
        session.add(models.AutoFunActiveTask(fun_item_id=chosen.id, task_id=task.id))
        active_count += 1
        logger.info('autofun_task_created', fun_item_id=chosen.id, task_id=task.id)


def log_failure(session: Session, job: models.Job, error: str) -> None:
    """Log a failed daily run at error level, so the fleet's error signatures see it recur."""
    logger.error('life.job.failed', job_id=job.id, job_kind=job.kind, occurrence=job.occurrence, error=error)
