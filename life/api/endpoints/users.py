from copy import deepcopy
from typing import Any

import structlog
from fastapi import APIRouter
from fastapi import HTTPException
from fastapi import status
from sqlalchemy.orm import Session

from life import models
from life import schemas
from life.api.endpoints.auth import CurrentUser
from life.api.endpoints.auth import DbSession

logger = structlog.get_logger()
router = APIRouter()


def deep_merge(current_preferences, update):
    """Recursively merge nested dictionaries."""
    current = deepcopy(current_preferences)
    for key, value in update.items():
        if isinstance(value, dict) and key in current and isinstance(current[key], dict):
            current[key] = deep_merge(current[key], value)
        else:
            current[key] = value
    return current


@router.get('/me', response_model=schemas.User, status_code=status.HTTP_200_OK)
def me(user: CurrentUser):
    """The person, the users row `life.person.the_person` reads."""
    return user


def merge_user_preferences(db_user: models.User, update_data: dict, session: Session) -> models.User:
    """Helper function to update user preferences with error handling."""
    try:
        db_user.preferences = deep_merge(db_user.preferences, update_data)
    except ValueError as e:
        logger.error('preferences_update_failed', error=str(e))
        raise HTTPException(status_code=status.HTTP_422_UNPROCESSABLE_CONTENT, detail=str(e)) from e
    except Exception as e:
        logger.error('preferences_update_error', error=str(e), error_type=type(e).__name__)
        raise HTTPException(status_code=status.HTTP_500_INTERNAL_SERVER_ERROR, detail='An unexpected error occurred') from e

    session.commit()
    session.refresh(db_user)
    return db_user


@router.patch('/me/preferences', response_model=schemas.User, status_code=status.HTTP_200_OK)
def update_my_preferences(update_data: dict[str, Any], user: CurrentUser, session: DbSession):
    """Merge `update_data` into the person's preferences."""
    logger.debug('user_preferences_update', update_data=update_data)

    # The session attached to the CurrentUser has gone out of scope, must re-attach to the new session
    db_user = session.merge(user)
    return merge_user_preferences(db_user, update_data, session)
