from copy import deepcopy
from typing import Any

import structlog
from fastapi import APIRouter
from fastapi import HTTPException
from fastapi import Response
from fastapi import status
from sqlalchemy import select
from sqlalchemy.orm import Session

from life import models
from life import schemas
from life.api.endpoints.auth import CurrentUser
from life.api.endpoints.auth import DbSession
from life.api.exceptions import ForbiddenException
from life.api.exceptions import NotFoundException
from life.api.exceptions import Refusal
from life.services.row_limit import RowLimit
from life.services.row_limit import apply_row_limit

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


def require_own_data_or_admin(
    current_user: models.User,
    target_user_id: int | None = None,
    target_alt_id: int | None = None,
    operation: str = 'access your own user data',
) -> None:
    """Ensure user can only access their own data unless they're admin."""
    is_accessing_own_data = (target_user_id is not None and current_user.id == target_user_id) or (
        target_alt_id is not None and current_user.alternative_id == target_alt_id
    )

    if not is_accessing_own_data and not current_user.is_admin:
        raise ForbiddenException(f'can only {operation}', logger)


def refuse_taken_email(session: Session, email: str, exclude_id: int | None = None) -> None:
    """Answer 409 for an email another account holds, where `uq_users_email` would answer 500."""
    query = select(models.User.id).where(models.User.email == email)
    if exclude_id is not None:
        query = query.where(models.User.id != exclude_id)
    if session.scalar(query) is not None:
        logger.warning('user_email_taken')
        raise HTTPException(status_code=status.HTTP_409_CONFLICT, detail=Refusal.EMAIL_TAKEN)


@router.get('', response_model=list[schemas.User], status_code=status.HTTP_200_OK)
def read_many(session: DbSession, limit: RowLimit = None):
    """List all users."""
    query = select(models.User)
    return list(session.scalars(apply_row_limit(query, limit)).all())


@router.get('/me', response_model=schemas.User, status_code=status.HTTP_200_OK)
def me(user: CurrentUser):
    """The user the request authenticated as."""
    return user


@router.get('/{id}', response_model=schemas.User, status_code=status.HTTP_200_OK)
def read_one(id: int, session: DbSession, user: CurrentUser):
    """Get user by ID. Users can access their own data, and an admin any user's."""
    require_own_data_or_admin(user, target_user_id=id)
    if db_user := session.get(models.User, id):
        return db_user
    raise NotFoundException('user', id, logger)


@router.post('', response_model=schemas.User, status_code=status.HTTP_201_CREATED, dependencies=None)
def create(user: schemas.UserCreate, session: DbSession, caller: CurrentUser):
    """While signups are open, this takes any caller; once they close, only an admin.

    No model is scoped per user, so that account reaches the same tasks and books as the admin.
    """
    if not caller.is_admin and not session.scalars(select(models.AdminSettings.is_signup_open)).one():
        logger.warning('signup_refused', reason=Refusal.SIGNUPS_CLOSED)
        raise HTTPException(status_code=status.HTTP_400_BAD_REQUEST, detail=Refusal.SIGNUPS_CLOSED)
    refuse_taken_email(session, user.email)
    db_obj = models.User(**user.model_dump())
    session.add(db_obj)
    session.commit()
    session.refresh(db_obj)
    return db_obj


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
    """Update the current user's preferences."""
    logger.debug('user_preferences_update', update_data=update_data)

    # The session attached to the CurrentUser has gone out of scope, must re-attach to the new session
    db_user = session.merge(user)
    return merge_user_preferences(db_user, update_data, session)


@router.patch('/{id}/preferences', response_model=schemas.User, status_code=status.HTTP_200_OK)
def update_user_preferences(
    id: int,
    update_data: dict[str, Any],
    user: CurrentUser,
    session: DbSession,
):
    """Update a specific user's preferences.

    Users can only update their own preferences unless they are admin.
    """
    require_own_data_or_admin(user, target_user_id=id, operation='update your own preferences')
    logger.debug('user_preferences_update', user_id=id, update_data=update_data)

    if not (db_user := session.get(models.User, id)):
        raise NotFoundException('user', id, logger)

    return merge_user_preferences(db_user, update_data, session)


@router.delete('/{id}', status_code=status.HTTP_204_NO_CONTENT)
def delete(id: int, session: DbSession, user: CurrentUser):
    """Delete a user other than the caller."""
    if user.id == id:
        raise ForbiddenException(Refusal.CANNOT_DELETE_OWN_ACCOUNT, logger)

    if doomed := session.get(models.User, id):
        session.delete(doomed)
        session.commit()
        return Response(status_code=status.HTTP_204_NO_CONTENT)

    raise NotFoundException('user', id, logger)


@router.patch('/{id}', response_model=schemas.User, status_code=status.HTTP_200_OK)
def update(id: int, update: schemas.UserUpdate, session: DbSession, user: CurrentUser):
    """Update a user. Users can update only their own data unless they are admin, and only an admin may send `is_admin`."""
    require_own_data_or_admin(user, target_user_id=id, operation='update your own user data')
    update_data = update.model_dump(exclude_unset=True)
    if 'is_admin' in update_data and not user.is_admin:
        raise ForbiddenException(Refusal.ADMIN_REQUIRED, logger)
    logger.debug('user_update', user_id=id, update_data=update_data)

    if db_user := session.get(models.User, id):
        if 'email' in update_data:
            refuse_taken_email(session, update_data['email'], exclude_id=id)
        for attr, value in update_data.items():
            setattr(db_user, attr, value)
        session.commit()
        session.refresh(db_user)
        return db_user

    raise NotFoundException('user', id, logger)


@router.get('/alt/{alternative_id}', response_model=schemas.User, status_code=status.HTTP_200_OK)
def read_by_alternative_id(alternative_id: int, session: DbSession, user: CurrentUser):
    """Get user by alternative ID. Users can access only their own data unless they are admin."""
    query = select(models.User).where(models.User.alternative_id == alternative_id)
    if db_user := session.execute(query).scalars().first():
        require_own_data_or_admin(user, target_alt_id=alternative_id)
        return db_user

    raise NotFoundException('user with alternative_id', alternative_id, logger)


@router.get('/email/{email}', response_model=schemas.User | None, status_code=status.HTTP_200_OK)
def read_by_email(email: str, session: DbSession):
    """Get user by email address."""
    query = select(models.User).where(models.User.email == email)
    if user := session.execute(query).scalars().first():
        return user
    raise NotFoundException('user with email', email, logger)
