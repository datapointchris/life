# Scheduler

## The daily tasks are recurring kinds in the job queue

life runs no scheduler process. The daily tasks are kinds in the API's job
queue, `life/api/jobs.py`, whose worker thread runs in every API process. A
kind whose `JobKind` carries a `schedule` recurs. `life/api/daily_tasks.py`
holds both handlers.

| Kind | Purpose |
| --- | --- |
| `autotasks` | Create a Task from each AutoTask template that is due today and under its open-copy limit |
| `autofun` | Sync AutoFun active tasks and fill open slots from the fun list |

`daily_task` in `life/api/jobs.py` sets each kind's policy, its schedule
included. The scheduler page shows the schedule as the code holds it.

`queue_due_occurrences` in `life/api/jobs.py` is the tick. Every worker runs it
every few seconds, between jobs as well as when idle, so a backlog of due work
never holds back a schedule.

- **No worker leads.** Every worker ticks, and the unique index on
  `jobs.occurrence` admits one row per occurrence, as Solid Queue's recurring
  executions do. Work queued once leaves `occurrence` null, and nulls never
  conflict.
- **The tick reads before it inserts.** It skips each occurrence a row already
  holds, so a steady tick spends no identity values. The conflict clause covers
  two workers racing.
- **A missed 01:00 runs once, late.** The tick queues only the latest
  occurrence due, so an outage queues no backlog of days.
- **An occurrence is named for its day on the person's calendar**, such as
  `autotasks@2026-12-20`. The row's `due_at` holds the instant. A zone changed
  after a day's run names that day the same, so the day never runs twice.
- **Two runs of one kind never overlap.** Run now and the day's occurrence can
  be due together, and each run counts what the last one added. A kind with
  `one_at_a_time` takes a Postgres advisory lock for its run's transaction, so
  the second run waits for the first one's writes.
- **A failed daily run is not retried.** Its `failed` hook logs
  `life.job.failed` at error level with the kind and the occurrence. The next
  01:00, or Run now, queues a new row.
- **A daily run's deadline is short.** Both handlers read and write life's
  database alone, so `DAILY_TASK_DEADLINE` allows seconds of work with room to
  spare. The claim's lease is that plus `CLAIM_MARGIN`.
- **Finished rows stay.** A daily kind keeps its rows for good, because they
  are the scheduler page's history. A deleted row would also free its
  occurrence for the tick to queue again.
- **A run's writes are audited as `jobs/<kind>`**, with the row's id as the
  trail's `job_run_id`.

## A pause defers the run, and Run now queues one apart from the schedule

A row in `job_kinds_paused` pauses its kind until `until`, or until Resume
deletes it. The tick ignores a pause past its `until`. A pause holds back the
occurrences that fall inside it. Once it ends, by Resume or by its `until`,
the next tick queues the latest occurrence due, once, as it does after an
outage. autofun's pause lives there too, so the AutoFun page's toggle and the
admin Scheduler tab show one state.

Run now inserts a row of the kind due now, with no `occurrence`. It runs
whatever the pause says, and it leaves the next 01:00 to run as usual.

## The scheduler page and `life scheduler` read the queue

`/admin/scheduler/jobs` lists each recurring kind with its schedule, the
person's zone, the next due time, the pause and the latest row.
`/admin/scheduler/jobs/{kind}/pause`, `/resume` and `/run` act on one kind.
`/admin/scheduler/history?kind=` reads its finished rows, newest first.
`life scheduler list`, `pause`, `resume`, `run` and `runs` call the same five
routes.

Migration `0acf63312520` copied every `admin.scheduler_job_runs` row into
`jobs` as a finished row. Each copied daily run carries the occurrence the tick
names for it, so the first tick after the move queued nothing for that day. A
retired job's rows, such as `docker_prune`, keep their job id as the kind,
which no worker claims or deletes. Migration `da20c22ae1b5` then dropped
`admin.scheduler_job_runs`.

## The daily tasks keep the person's calendar

Every time above is read in the person's `timezone` preference, on the
person's users row. No task, autotask or habit row records which user it
belongs to, so the person is the one user a job can ask.
`person_calendar_zone` in `life/person.py` answers UTC while the person has no
preference, and while the users table is empty.

The tick reads the zone on every pass, so a zone changed in settings moves the
next 01:00 at once. A day already run keeps its occurrence, so the change runs
no day twice. `run_autotasks` reads it on every run too. An autotask's
first and last runs are instants, and the zone turns each into a day on the
person's calendar.

`run_autofun` reads `autofun.max_concurrent` and `autofun.task_window_days`
from the person's preferences. With no person row it logs
`autofun_no_person` and adds nothing.

## An autotask counts from its last close and run, or from its first run

Each template has an `anchor`, and the anchor decides the day its next copy is
due. Both count in calendar units, which needs a pendulum `Date`: a pendulum
month added to a stdlib `date` is 30 days.

| Anchor | Next copy is due | Open copies |
| --- | --- | --- |
| `completion` | one step after the later of the last copy's close and the last run | one at a time |
| `calendar` | on the first run's day plus whole steps | up to `max_concurrent` |

A `completion` template suits upkeep that grows from the last time it was
done. Nails trimmed four days late are next due two weeks after that trim,
not ten days later. Copies are found through `tasks.autotask_id`. The last run
counts as well as the last close, because a copy deleted while open never
closes. Without it the next night would make a new copy.

A `calendar` template keeps fixed dates. A monthly one first run on January 31
is due on February 28 and then on March 31, and one first run on the 15th
stays on the 15th. A run held back at `max_concurrent` does not move the ones
after it.

## The task list is ordered at read time

Open tasks read in `pinned DESC, rank_at ASC, add_date ASC` order. A task's
`rank_at` is its creation plus its window, and snooze and drag move it, so
the order is right at every read. The windows are described in
`docs/tasks.md`.
