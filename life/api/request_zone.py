"""The IANA zone a request's calendar questions are answered in.

"Which day is today" and "which day does this instant fall on" have no answer
without a zone. A caller naming one in `timezone` gets it: the CLI sends the zone
of the machine it runs on. Otherwise the answer is the user's calendar zone,
which is their `timezone` preference, or UTC before the web app has set one. A
scoped client has no preference, so it gets UTC unless it names a zone.
"""

import datetime as dt
from typing import Annotated
from zoneinfo import ZoneInfo

from fastapi import Depends
from fastapi import Query

from life import models
from life.api.caller import CurrentCaller
from life.iana_zone import IanaZone
from life.models.user import CALENDAR_FALLBACK_ZONE


def request_zone(
    caller: CurrentCaller,
    timezone: Annotated[IanaZone | None, Query(description='IANA zone for the calendar; defaults to the user preference')] = None,
) -> str:
    if timezone:
        return timezone
    return caller.calendar_zone if isinstance(caller, models.User) else CALENDAR_FALLBACK_ZONE


RequestZone = Annotated[str, Depends(request_zone)]


def today_in(zone: str) -> dt.date:
    return dt.datetime.now(ZoneInfo(zone)).date()
