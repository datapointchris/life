import structlog
from fastapi import APIRouter
from fastapi import Response
from fastapi import status
from sqlalchemy import select
from sqlalchemy.orm import Session
from sqlalchemy.orm import selectinload

from life import models
from life import schemas
from life.api.endpoints.auth import DbSession
from life.api.exceptions import NotFoundException
from life.api.lookup_vocabulary import lookup_names_in_declared_order
from life.models.box import BOX_SIZES
from life.services.row_limit import RowLimit
from life.services.row_limit import apply_row_limit

logger = structlog.get_logger()
router = APIRouter()


@router.get('/search', response_model=list[tuple[schemas.Box, schemas.BoxItem]], status_code=status.HTTP_200_OK)
def search(q: str, session: DbSession):
    """This search is different from the other searches as it joins the Box and BoxItem tables and returns a list of tuples of Box and
    BoxItem objects instead of only BoxItem objects.
    """
    logger.debug('box_search', query=q)
    items = (
        select(models.Box, models.BoxItem)
        .join(models.Box)
        .options(selectinload(models.Box.items))
        .filter(models.BoxItem.name.ilike('%' + q + '%'))
    )
    results = session.execute(items).all()
    logger.debug('box_search_results', count=len(results))
    return list(results)


@router.get('/vocabulary', response_model=schemas.BoxVocabulary, status_code=status.HTTP_200_OK)
def vocabulary(session: DbSession):
    """Every size a box accepts, so a client reads them rather than keeping a copy."""
    return schemas.BoxVocabulary(size=lookup_names_in_declared_order(session, models.BoxSize.name, BOX_SIZES))


@router.get('/boxes', response_model=list[schemas.Box], status_code=status.HTTP_200_OK)
def read_many_boxes(session: DbSession, limit: RowLimit = None):
    query = select(models.Box).options(selectinload(models.Box.items)).order_by(models.Box.number)
    results = list(session.scalars(apply_row_limit(query, limit)).all())
    return results


@router.post('/boxes', response_model=schemas.Box, status_code=status.HTTP_201_CREATED)
def create_box(box: schemas.BoxCreate, session: DbSession):
    db_obj = models.Box(**box.model_dump(), essential=False, warm=False, liquid=False)
    session.add(db_obj)
    session.commit()
    session.refresh(db_obj)
    return db_obj


@router.get('/boxes/{id}', response_model=schemas.Box, status_code=status.HTTP_200_OK)
def read_one_box(id: int, session: DbSession):
    if box := session.get(models.Box, id):
        return box
    raise NotFoundException('box', id, logger)


@router.delete('/boxes/{id}', status_code=status.HTTP_204_NO_CONTENT)
def delete_box(id: int, session: DbSession):
    if box := session.get(models.Box, id):
        # orphan items in box
        for item in box.items:
            item.box_id = None
            logger.debug('box_item_orphaned', item_name=item.name, box_id=id, box_name=box.name)
        session.delete(box)
        session.commit()
        return {'message': 'Item deleted'}
    raise NotFoundException('box', id, logger)


@router.patch('/boxes/{id}', response_model=schemas.Box, status_code=status.HTTP_200_OK)
def update_box(id: int, update: schemas.BoxUpdate, session: DbSession):
    update_data = update.model_dump(exclude_unset=True)
    logger.debug('box_update', box_id=id, update_data=update_data)
    if obj := session.get(models.Box, id):
        for attr, value in update_data.items():
            setattr(obj, attr, value)
        session.commit()
        session.refresh(obj)
        return obj
    raise NotFoundException('box', id, logger)


@router.get('/items', response_model=list[schemas.BoxItem], status_code=status.HTTP_200_OK)
def read_many_items(session: DbSession, limit: RowLimit = None):
    query = select(models.BoxItem).order_by(models.BoxItem.name)
    return list(session.scalars(apply_row_limit(query, limit)).all())


def update_box_details_based_on_contents(box: models.Box, session: Session):
    """Update the box details based on the items in the box.

    When a new item is added or deleted from the box, see if it changes the box details
    """
    for attr in ('liquid', 'warm', 'essential'):
        value = any(getattr(item, attr) for item in box.items)
        if value != getattr(box, attr):
            setattr(box, attr, value)
            logger.debug('box_attr_changed', box_id=box.id, attr=attr, new_value=getattr(box, attr))
    session.commit()


@router.post('/items', response_model=schemas.BoxItem, status_code=status.HTTP_201_CREATED)
def create_item(item: schemas.BoxItemCreate, session: DbSession):
    db_obj = models.BoxItem(**item.model_dump())
    session.add(db_obj)
    session.commit()
    update_box_details_based_on_contents(db_obj.box, session)
    session.refresh(db_obj)
    return db_obj


@router.get('/items/orphans', response_model=list[schemas.BoxItem], status_code=status.HTTP_200_OK)
def read_many_orphans(session: DbSession):
    query = select(models.BoxItem).filter(models.BoxItem.box_id.is_(None)).order_by(models.BoxItem.name)
    return list(session.scalars(query).all())


@router.get('/items/{id}', response_model=schemas.BoxItem, status_code=status.HTTP_200_OK)
def read_one_item(id: int, session: DbSession):
    if item := session.get(models.BoxItem, id):
        return item
    raise NotFoundException('box item', id, logger)


@router.delete('/items/{id}', status_code=status.HTTP_204_NO_CONTENT)
def delete_item(id: int, session: DbSession):
    if item := session.get(models.BoxItem, id):
        box = item.box
        session.delete(item)
        session.commit()
        if box:  # if item was in a box and not an orphan
            update_box_details_based_on_contents(box, session)
        return Response(status_code=status.HTTP_204_NO_CONTENT)
    raise NotFoundException('box item', id, logger)


@router.patch('/items/{id}', response_model=schemas.BoxItem, status_code=status.HTTP_200_OK)
def update_item(id: int, update: schemas.BoxItemUpdate, session: DbSession):
    update_data = update.model_dump(exclude_unset=True)
    logger.debug('box_item_update', item_id=id, update_data=update_data)
    if obj := session.get(models.BoxItem, id):
        box_left = obj.box
        for attr, value in update_data.items():
            setattr(obj, attr, value)
        session.commit()
        session.refresh(obj)
        for box in {b for b in (box_left, obj.box) if b is not None}:
            update_box_details_based_on_contents(box, session)
        return obj
    raise NotFoundException('box item', id, logger)
