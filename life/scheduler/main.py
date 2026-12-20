import structlog
from apscheduler.jobstores.base import JobLookupError
from apscheduler.jobstores.sqlalchemy import SQLAlchemyJobStore
from apscheduler.schedulers.blocking import BlockingScheduler

from life.config import Settings
from life.database.session import create_session
from life.scheduler.jobs import get_jobs_to_add
from life.scheduler.jobs import person_calendar_zone

logger = structlog.get_logger()

# Ids of stored jobs that `get_jobs_to_add` does not name. A stored job whose function is gone
# fails its restore, so the scheduler deletes each by id before any read restores it.
RETIRED_JOB_IDS = ('make_logs', 'docker_prune_weekly')


def get_jobstore(settings: Settings) -> SQLAlchemyJobStore:
    logger.info('jobstore_creating')
    jobstore = SQLAlchemyJobStore(url=settings.sqlalchemy.db_uri)
    logger.info('jobstore_created', jobstore=str(jobstore))
    return jobstore


def create_scheduler(settings: Settings) -> BlockingScheduler:
    logger.info('scheduler_initializing')
    with create_session(settings) as session:
        zone = person_calendar_zone(session, settings)
    logger.info('scheduler_calendar_zone', zone=zone.key)
    scheduler = BlockingScheduler(timezone=zone)
    logger.info('scheduler_type', class_name=scheduler.__class__.__name__)
    jobstore = get_jobstore(settings)
    scheduler.add_jobstore(jobstore, alias=settings.sqlalchemy.database, extend_existing=True)
    logger.info('jobstore_added', jobstore=str(jobstore))
    for job_id in RETIRED_JOB_IDS:
        try:
            jobstore.remove_job(job_id)
        except JobLookupError:
            continue
        logger.info('job_retired', job_id=job_id)
    for job in get_jobs_to_add(settings, zone):
        scheduler.add_job(**job.as_dict())
        logger.info('job_added', job_id=job.id)

    try:
        logger.info('scheduler_starting')
        scheduler.start()
    except KeyboardInterrupt, SystemExit:
        pass
    finally:
        logger.info('scheduler_shutting_down')
        scheduler.shutdown()
        logger.info('scheduler_shutdown_complete')

    return scheduler
