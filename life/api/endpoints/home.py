import structlog
from fastapi import APIRouter
from fastapi import Depends
from fastapi import Request
from fastapi import Response
from fastapi import status
from fastapi.responses import RedirectResponse
from sqlalchemy import text
from sqlalchemy.exc import OperationalError
from sqlalchemy.orm import Session

from life.api import API_PREFIX
from life.database.session import get_sqlalchemy_session

logger = structlog.get_logger()

router = APIRouter()


@router.get('/', include_in_schema=False, status_code=status.HTTP_200_OK)
def docs_redirect():
    """Homepage of API."""
    return RedirectResponse(url=f'{API_PREFIX}/docs')


@router.get('/health', include_in_schema=False, status_code=status.HTTP_200_OK)
def health():
    """Health check endpoint for container health monitoring."""
    return {'status': 'ok'}


@router.get('/ready', include_in_schema=False, status_code=status.HTTP_200_OK)
def ready(request: Request, response: Response, session: Session = Depends(get_sqlalchemy_session)):
    """503 until Postgres has answered this process once, and 200 from then on.

    It stays 200 through a later Postgres outage, so each request answers that
    outage with its own error rather than every pod leaving its Service at once.
    """
    if getattr(request.app.state, 'postgres_answered', False):
        return {'status': 'ok'}
    try:
        session.execute(text('SELECT 1'))
    except OperationalError as error:
        logger.warning('ready_postgres_unreachable', error=type(error.orig).__name__)
        response.status_code = status.HTTP_503_SERVICE_UNAVAILABLE
        return {'status': 'waiting for postgres'}
    request.app.state.postgres_answered = True
    return {'status': 'ok'}
