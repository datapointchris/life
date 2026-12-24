from typing import Annotated

import structlog
from fastapi import APIRouter
from fastapi import Query
from fastapi import Response
from fastapi import status

from life import models
from life import schemas
from life.api.endpoints.auth import DbSession
from life.api.exceptions import NotFoundException
from life.api.request_zone import RequestZone
from life.services.event_scope import EventScope
from life.services.event_scope import select_events
from life.services.row_limit import RowLimit
from life.services.row_limit import apply_row_limit

logger = structlog.get_logger()
router = APIRouter()


@router.get('', response_model=list[schemas.Event], status_code=status.HTTP_200_OK)
def read_many(
    session: DbSession,
    zone: RequestZone,
    when: Annotated[
        EventScope,
        Query(
            description=(
                "'upcoming' is today onward, soonest first. 'past' is before today, most recent first. "
                "'all' is every event in date order. Today is read in the request's zone."
            )
        ),
    ] = 'upcoming',
    limit: RowLimit = None,
):
    return list(session.scalars(apply_row_limit(select_events(when, zone), limit)).all())


@router.post('', response_model=schemas.Event, status_code=status.HTTP_201_CREATED)
def create(event: schemas.EventCreate, session: DbSession):
    logger.debug('event_create', date_from_app=str(event.date))
    db_obj = models.Event(**event.model_dump())
    session.add(db_obj)
    session.commit()
    session.refresh(db_obj)
    logger.debug('event_created', date_from_db=str(db_obj.date))
    return db_obj


@router.get('/{id}', response_model=schemas.Event, status_code=status.HTTP_200_OK)
def read_one(id: int, session: DbSession):
    if event := session.get(models.Event, id):
        return event
    raise NotFoundException('event', id, logger)


@router.delete('/{id}', status_code=status.HTTP_204_NO_CONTENT)
def delete(id: int, session: DbSession):
    if event := session.get(models.Event, id):
        session.delete(event)
        session.commit()
        return Response(status_code=status.HTTP_204_NO_CONTENT)

    raise NotFoundException('event', id, logger)


@router.patch('/{id}', response_model=schemas.Event, status_code=status.HTTP_200_OK)
def update(id: int, update: schemas.EventUpdate, session: DbSession):
    update_data = update.model_dump(exclude_unset=True)
    logger.debug('event_update', event_id=id, update_data=update_data)

    if event := session.get(models.Event, id):
        for attr, value in update_data.items():
            setattr(event, attr, value)
        session.commit()
        session.refresh(event)
        return event

    raise NotFoundException('event', id, logger)


@router.patch('/{id}/attend', response_model=schemas.Event, status_code=status.HTTP_200_OK)
def attend(id: int, session: DbSession):
    if event := session.get(models.Event, id):
        event.attending = True
        session.add(event)
        session.commit()
        session.refresh(event)
        return event

    raise NotFoundException('event', id, logger)
