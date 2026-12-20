import datetime as dt

from pydantic import AwareDatetime
from pydantic import BaseModel
from pydantic import ConfigDict


class JobRun(BaseModel):
    """One row of a recurring kind in the queue: a run due, running or finished."""

    model_config = ConfigDict(from_attributes=True)

    id: int
    kind: str
    occurrence: str | None = None
    status: str
    due_at: dt.datetime
    claimed_at: dt.datetime | None = None
    finished_at: dt.datetime | None = None
    failures: int
    error: str | None = None
    actor: str | None = None


class RecurringJob(BaseModel):
    """One recurring kind on the scheduler page: when it is next due, whether it is paused, and its latest run."""

    kind: str
    schedule: str
    # The person's zone, which the schedule is read in.
    zone: str
    next_due_at: dt.datetime
    paused: bool
    paused_until: dt.datetime | None = None
    last_run: JobRun | None = None


class JobKindPauseRequest(BaseModel):
    """A pause of a recurring kind. With no `until` it holds until resumed."""

    until: AwareDatetime | None = None
