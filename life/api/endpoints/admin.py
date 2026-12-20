from typing import Any

import pendulum
import structlog
from fastapi import APIRouter
from fastapi import Depends
from fastapi import HTTPException
from fastapi import Query
from fastapi import Request
from fastapi import status
from sqlalchemy import select

from life import models
from life import schemas
from life.api import smoke_tests
from life.api.endpoints.auth import CurrentUser
from life.api.endpoints.auth import DbSession
from life.api.time_window import TimeWindowQuery
from life.config import Settings
from life.config import get_settings
from life.scheduler.main import get_jobstore
from life.services.row_limit import CappedRowLimit
from life.services.row_limit import apply_row_limit
from life.services.time_window import apply_time_window

logger = structlog.get_logger()
router = APIRouter()


# --- Scheduler endpoints ---


def format_time_until(next_run_time) -> str:
    """Format the time until next run as a human-readable string."""
    if next_run_time is None:
        return 'Paused'
    return pendulum.interval(pendulum.now(next_run_time.tzinfo), next_run_time).in_words()


@router.get('/scheduler/jobs', response_model=list[schemas.SchedulerJob])
def list_scheduler_jobs(settings: Settings = Depends(get_settings)):
    """List all APScheduler jobs with their status."""
    jobstore = get_jobstore(settings=settings)
    jobs = jobstore.get_all_jobs()
    return [
        schemas.SchedulerJob(
            id=job.id,
            name=job.name,
            trigger=str(job.trigger),
            next_run_time=job.next_run_time,
            time_until_next_run=format_time_until(job.next_run_time),
            is_paused=job.next_run_time is None,
        )
        for job in jobs
    ]


@router.post('/scheduler/jobs/{job_id}/pause', response_model=schemas.SchedulerJob)
def pause_scheduler_job(job_id: str, settings: Settings = Depends(get_settings)):
    """Pause a scheduler job by setting next_run_time to None."""
    jobstore = get_jobstore(settings=settings)
    job = jobstore.lookup_job(job_id)
    if not job:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=f'Job {job_id} not found')
    job.next_run_time = None
    jobstore.update_job(job)
    logger.info('scheduler_job_paused', job_id=job_id)
    return schemas.SchedulerJob(
        id=job.id,
        name=job.name,
        trigger=str(job.trigger),
        next_run_time=None,
        time_until_next_run='Paused',
        is_paused=True,
    )


@router.post('/scheduler/jobs/{job_id}/resume', response_model=schemas.SchedulerJob)
def resume_scheduler_job(job_id: str, settings: Settings = Depends(get_settings)):
    """Resume a paused scheduler job by recalculating next_run_time."""
    jobstore = get_jobstore(settings=settings)
    job = jobstore.lookup_job(job_id)
    if not job:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=f'Job {job_id} not found')
    job.next_run_time = job.trigger.get_next_fire_time(None, pendulum.now())
    jobstore.update_job(job)
    logger.info('scheduler_job_resumed', job_id=job_id, next_run_time=str(job.next_run_time))
    return schemas.SchedulerJob(
        id=job.id,
        name=job.name,
        trigger=str(job.trigger),
        next_run_time=job.next_run_time,
        time_until_next_run=format_time_until(job.next_run_time),
        is_paused=False,
    )


@router.delete('/scheduler/jobs/{job_id}', status_code=status.HTTP_204_NO_CONTENT)
def delete_scheduler_job(job_id: str, settings: Settings = Depends(get_settings)):
    """Delete a scheduler job from the jobstore."""
    jobstore = get_jobstore(settings=settings)
    job = jobstore.lookup_job(job_id)
    if not job:
        raise HTTPException(status_code=status.HTTP_404_NOT_FOUND, detail=f'Job {job_id} not found')
    jobstore.remove_job(job_id)
    logger.info('scheduler_job_deleted', job_id=job_id)


@router.get('/scheduler/history', response_model=list[schemas.SchedulerJobRun])
def get_scheduler_history(
    session: DbSession,
    job_id: str | None = None,
    limit: CappedRowLimit = 50,
):
    """Get scheduler job run history, optionally filtered by job_id."""
    query = select(models.SchedulerJobRun).order_by(models.SchedulerJobRun.started_at.desc())
    if job_id:
        query = query.where(models.SchedulerJobRun.job_id == job_id)
    return list(session.scalars(apply_row_limit(query, limit)).all())


@router.get('/record-changes', response_model=list[schemas.RecordChange])
def read_record_changes(
    session: DbSession,
    window: TimeWindowQuery,
    table_name: str | None = Query(None, description="A table's full name, schema included where it has one: tasks, coffee.coffee_shops"),
    record_id: str | None = Query(None, description="The row's primary key as text"),
    actor: str | None = Query(None, description="Who made the write: a user's email, a service client's id, or scheduler/<job_name>"),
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
