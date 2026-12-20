"""The request-scoped types a route's signature takes.

Who is asking is `life.api.caller`, and this re-exports its two aliases so a
route imports everything it declares from one place.
"""

from typing import Annotated

from fastapi import Depends
from sqlalchemy.orm import Session

from life.api.caller import CurrentCaller
from life.api.caller import CurrentUser
from life.database.session import get_sqlalchemy_session

DbSession = Annotated[Session, Depends(get_sqlalchemy_session)]

__all__ = ['CurrentCaller', 'CurrentUser', 'DbSession']
