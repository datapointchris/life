"""One day's habits: which are still due, and which were done.

Every client reads the split from here rather than joining two collection reads
itself. A fallback key written once per client is a key each client can spell
differently, and one that does disagrees with the others without anything
failing.
"""

import datetime as dt

from sqlalchemy import select
from sqlalchemy.orm import Session

from life import models
from life import schemas
from life.services import habit_checklist


def board(session: Session, day: dt.date, zone: str) -> schemas.HabitsDay:
    """`day`'s board: the current habits still due, those done, and each one's checklist.

    `zone` is echoed back beside the day it resolved, so a caller that sent
    neither can see which day it got.
    """
    # `placement` ties every completion carrying no `habit_id`, and `list.sort`
    # is stable, so an unordered SELECT would leave their order to the planner.
    # Newest first is what `/habits/completed` already answers.
    current = list(session.scalars(select(models.Habit).filter(models.Habit.is_current.is_(True)).order_by(models.Habit.id)).all())
    completed = list(
        session.scalars(
            select(models.HabitCompleted).filter(models.HabitCompleted.complete_date == day).order_by(models.HabitCompleted.id.desc())
        ).all()
    )

    due = sorted(still_due(current, completed), key=lambda h: placement(h.id))
    completed.sort(key=lambda c: placement(c.habit_id))
    return schemas.HabitsDay(
        date=day,
        timezone=zone,
        due=due,
        completed=completed,
        current_total=len(current),
        checklists=habit_checklist.checklists(session, current, day),
    )


def habit_key(name: str, category_id: int) -> str:
    """What identifies a habit to a completion that carries no `habit_id`.

    The category is part of the key because a name alone is not unique: a `Read`
    under Health and a `Read` under Mind are two habits, and one completion of
    either would otherwise tick off both.
    """
    return f'{category_id}\x00{name}'


def still_due(current: list[models.Habit], completed: list[models.HabitCompleted]) -> list[models.Habit]:
    """The current habits with no completion among `completed`.

    A completion carrying `habit_id` is matched by it, so a habit renamed since
    does not read as due again. One carrying none falls back to name and
    category, which is all such a row has — that is every completion recorded
    before the column existed, and every one whose habit has been deleted.
    """
    done_ids = {c.habit_id for c in completed if c.habit_id is not None}
    done_keys = {habit_key(c.name, c.category_id) for c in completed if c.habit_id is None}
    return [h for h in current if h.id not in done_ids and habit_key(h.name, h.category_id) not in done_keys]


def placement(habit_id: int | None) -> tuple[int, int]:
    """Where a row sits on the board, by the id of the habit it stands for.

    An id never changes, so a habit holds its place all day and ticking one off
    shuffles nothing around it. A completion carrying no `habit_id` has no habit
    to place it by, so the first element sends it after every row that has one.
    """
    if habit_id is None:
        return (1, 0)
    return (0, habit_id)
