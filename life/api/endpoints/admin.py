import datetime as dt
from typing import Any

import structlog
from fastapi import APIRouter
from fastapi import Depends
from fastapi import HTTPException
from fastapi import Query
from fastapi import Request
from fastapi import status
from sqlalchemy import select
from sqlalchemy.orm import Session

from life import models
from life import schemas
from life.api import jobs
from life.api import smoke_tests
from life.api.endpoints.auth import CurrentUser
from life.api.endpoints.auth import DbSession
from life.api.time_window import TimeWindowQuery
from life.config import Settings
from life.config import get_settings
from life.person import person_calendar_zone
from life.services.row_limit import CappedRowLimit
from life.services.row_limit import apply_row_limit
from life.services.time_window import apply_time_window

logger = structlog.get_logger()
router = APIRouter()


# --- Scheduler endpoints: the queue's recurring kinds ---


def recurring_job(session: Session, kind: str, settings: Settings) -> schemas.RecurringJob:
    """One recurring kind as the scheduler page shows it, read now."""
    schedule = jobs.recurring_kinds().get(kind)
    if schedule is None:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=f'No recurring task is named {kind!r}')
    now = dt.datetime.now(dt.UTC)
    zone = person_calendar_zone(session, settings)
    paused = jobs.paused_kinds(session, now)
    latest = select(models.Job).where(models.Job.kind == kind).order_by(models.Job.due_at.desc(), models.Job.id.desc()).limit(1)
    return schemas.RecurringJob(
        kind=kind,
        schedule=str(schedule),
        zone=zone.key,
        next_due_at=schedule.next_due(now, zone),
        paused=kind in paused,
        paused_until=paused.get(kind),
        last_run=session.scalars(latest).first(),
    )


@router.get('/scheduler/jobs', response_model=list[schemas.RecurringJob])
def list_recurring_jobs(session: DbSession, settings: Settings = Depends(get_settings)):
    """Every recurring task the queue runs, with its next due time, its pause and its latest run."""
    return [recurring_job(session, kind, settings) for kind in jobs.recurring_kinds()]


@router.post('/scheduler/jobs/{kind}/pause', response_model=schemas.RecurringJob)
def pause_recurring_job(
    kind: str, session: DbSession, pause: schemas.JobKindPauseRequest | None = None, settings: Settings = Depends(get_settings)
):
    """Stop the tick queueing a recurring task, until `until` or until it is resumed."""
    recurring_job(session, kind, settings)
    jobs.pause_kind(session, kind, pause.until if pause else None)
    return recurring_job(session, kind, settings)


@router.post('/scheduler/jobs/{kind}/resume', response_model=schemas.RecurringJob)
def resume_recurring_job(kind: str, session: DbSession, settings: Settings = Depends(get_settings)):
    """End a pause. An occurrence the pause held back runs at once, once."""
    recurring_job(session, kind, settings)
    jobs.resume_kind(session, kind)
    return recurring_job(session, kind, settings)


@router.post('/scheduler/jobs/{kind}/run', response_model=schemas.RecurringJob, status_code=status.HTTP_202_ACCEPTED)
def run_recurring_job_now(kind: str, session: DbSession, settings: Settings = Depends(get_settings)):
    """Queue one run of a recurring task now, apart from its schedule and any pause."""
    recurring_job(session, kind, settings)
    jobs.queue_run_now(session, kind)
    return recurring_job(session, kind, settings)


@router.get('/scheduler/history', response_model=list[schemas.JobRun])
def get_scheduler_history(
    session: DbSession,
    kind: str | None = Query(None, description='One kind, such as autotasks. Without it, every recurring kind'),
    limit: CappedRowLimit = 50,
):
    """Finished runs of the recurring tasks, newest first. A retired kind's copied runs read by its name."""
    kinds = [kind] if kind else list(jobs.recurring_kinds())
    query = (
        select(models.Job)
        .where(models.Job.kind.in_(kinds), models.Job.status.in_(('done', 'failed')))
        .order_by(models.Job.due_at.desc(), models.Job.id.desc())
    )
    return list(session.scalars(apply_row_limit(query, limit)).all())


@router.get('/record-changes', response_model=list[schemas.RecordChange])
def read_record_changes(
    session: DbSession,
    window: TimeWindowQuery,
    table_name: str | None = Query(None, description="A table's full name, schema included where it has one: tasks, coffee.coffee_shops"),
    record_id: str | None = Query(None, description="The row's primary key as text"),
    actor: str | None = Query(None, description="Who made the write: a user's email, a service client's id, or jobs/<kind>"),
    limit: CappedRowLimit = 100,
):
    """Writes to any table, newest first, each naming who made it."""
    query = select(models.RecordChange).order_by(models.RecordChange.changed_at.desc(), models.RecordChange.id.desc())
    for column, value in (
        (models.RecordChange.table_name, table_name),
        (models.RecordChange.record_id, record_id),
        (models.RecordChange.actor, actor),
    ):
        if value is not None:
            query = query.where(column == value)
    query = apply_time_window(query, models.RecordChange.changed_at, window, zone=None)
    return list(session.scalars(apply_row_limit(query, limit)).all())


# --- Smoke tests ---


@router.post('/smoke-tests', response_model=schemas.admin.SmokeTestReport)
async def run_smoke_tests_endpoint(request: Request, user: CurrentUser, settings: Settings = Depends(get_settings)):
    """Run smoke tests against all GET endpoints."""
    logger.info('smoke_tests_requested', user_id=user.id)
    return await smoke_tests.run_smoke_tests(request.app, settings)


# --- Config ---

SENSITIVE_FIELD_KEYWORDS = {'key', 'secret', 'password', 'token'}


def mask_settings_value(key: str, value: object) -> Any:
    """Mask sensitive settings values based on field name."""
    key_lower = key.lower()
    if any(keyword in key_lower for keyword in SENSITIVE_FIELD_KEYWORDS):
        return '***MASKED***'
    return value


def serialize_settings_section(section: object) -> dict:
    """Serialize a settings section to a dict with secrets masked."""
    result = {}
    for attr in sorted(dir(section)):
        if attr.startswith('_'):
            continue
        value = getattr(section, attr)
        if callable(value):
            continue
        if hasattr(value, '__dict__') and value is not None and not isinstance(value, str | list | dict | int | float | bool):
            result[attr] = serialize_settings_section(value)
        else:
            result[attr] = mask_settings_value(attr, value)
    return result


@router.get('/config', response_model=list[schemas.admin.EnvironmentConfigSection])
def get_environment_config(settings: Settings = Depends(get_settings)):
    """Get environment configuration with sensitive values masked."""
    sections = []
    for attr in sorted(dir(settings)):
        if attr.startswith('_'):
            continue
        value = getattr(settings, attr)
        if callable(value):
            continue
        if hasattr(value, '__dict__') and value is not None and not isinstance(value, str | list | dict | int | float | bool):
            sections.append(
                schemas.admin.EnvironmentConfigSection(
                    name=attr,
                    settings=serialize_settings_section(value),
                )
            )
        else:
            if not sections or sections[0].name != '_general':
                sections.insert(0, schemas.admin.EnvironmentConfigSection(name='_general', settings={}))
            sections[0].settings[attr] = mask_settings_value(attr, value)
    return sections
