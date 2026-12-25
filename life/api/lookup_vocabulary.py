"""Reads a lookup table's values for a `vocabulary` route, which tells a client what a write accepts."""

from sqlalchemy import select
from sqlalchemy.orm import InstrumentedAttribute
from sqlalchemy.orm import Session


def lookup_names_in_declared_order(session: Session, lookup: InstrumentedAttribute, declared: list[str]) -> list[str]:
    """The lookup table's values, the declared ones first in their order, then any added beyond them.

    The declared order carries meaning a sort would lose: easy, medium, hard.
    """
    names = set(session.scalars(select(lookup)).all())
    return [name for name in declared if name in names] + sorted(names - set(declared))
