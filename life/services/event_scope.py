"""Which events a scope selects, and their order, with today read in a zone."""

import datetime as dt
from typing import Literal
from zoneinfo import ZoneInfo

from sqlalchemy import Select
from sqlalchemy import select

from life import models

EventScope = Literal['upcoming', 'past', 'all']


def select_events(scope: EventScope, zone: str) -> Select:
    """'upcoming' is today onward, soonest first. 'past' is before today, most recent first. 'all' is every event in date order."""
    # Filtering and ordering resolve the reading against each event's own zone.
    # `date` alone is a wall clock somewhere else, so comparing it puts a 09:00 in
    # Tokyo after an 08:00 in New York, thirteen hours the wrong way.
    resolved = models.Event.date.op('AT TIME ZONE')(models.Event.timezone)
    request_zone = ZoneInfo(zone)
    today_opens = dt.datetime.combine(dt.datetime.now(request_zone).date(), dt.time.min, tzinfo=request_zone)
    query = select(models.Event)
    if scope == 'upcoming':
        return query.where(resolved >= today_opens).order_by(resolved.asc())
    if scope == 'past':
        return query.where(resolved < today_opens).order_by(resolved.desc())
    return query.order_by(resolved.asc())
