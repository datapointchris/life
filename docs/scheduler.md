# Scheduler

## The daily tasks are recurring kinds in the job queue

life runs no scheduler process. The daily tasks are kinds in the API's job
queue, `life/api/jobs.py`, whose worker thread runs in every API process. A
kind whose `JobKind` carries a `schedule` recurs. `life/api/daily_tasks.py`
holds both handlers.

| Kind | Schedule | Purpose |
| --- | --- | --- |
| `autotasks` | daily at 01:00 | Create a Task from each AutoTask template that is due today and under its open-copy limit |
| `autofun` | daily at 01:00 | Sync AutoFun active tasks and fill open slots from the fun list |

```python
# ~/webapps/life/life/api/jobs.py
def idle_pass(session, now, settings):                    # every worker, whenever no job is due
    sweep(session, now)
    delete_finished(session, now)
    queue_due_occurrences(session, now, settings)         # the tick

def queue_due_occurrences(session, now, settings):
    zone = person_calendar_zone(session, settings)        # read on every tick
    for kind, schedule in recurring_kinds().items():
        if kind in paused_kinds(session, now):            # job_kinds_paused, until `until` passes
            continue
        due = schedule.last_due(now, zone)                # the latest 01:00 at or before now
        insert(Job).values(kind=kind, occurrence=occurrence_name(kind, due), due_at=due,
                           actor=f'jobs/{kind}').on_conflict_do_nothing(index_elements=['occurrence'])
```

- **No worker leads.** Every worker ticks, and the unique index on
  `jobs.occurrence` admits one row per occurrence, as Solid Queue's recurring
  executions do. Work queued once leaves `occurrence` null, and nulls never
  conflict.
- **A missed 01:00 runs once, late.** The tick queues only the latest
  occurrence due, so an outage queues no backlog of days.
- **An occurrence is named for its due time on the person's clock**, such as
  `autotasks@2026-12-20T01:00:00-05:00`.
- **A daily run fails once and stays failed.** Each kind's `max_failures` is 1,
  as the daily run always was. Its `failed` hook logs `life.job.failed` at
  error level with the kind and the occurrence. Run now on the scheduler page
  starts it again.
- **A daily run's deadline is five minutes.** Both handlers read and write
  life's database alone, so the claim's lease is that plus `CLAIM_MARGIN`.
- **Finished rows stay.** Each kind's `kept` is None, so its rows are the
  scheduler page's history. A row deleted would also free its occurrence for
  the tick to queue again.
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

## The scheduler page reads the queue

`/admin/scheduler/jobs` lists each recurring kind with its schedule, the
person's zone, the next due time, the pause and the latest row.
`/admin/scheduler/jobs/{kind}/pause`, `/resume` and `/run` act on one kind.
`/admin/scheduler/history?kind=` reads its finished rows, newest first.

Migration `0acf63312520` copied every `admin.scheduler_job_runs` row into
`jobs` as a finished row. Each copied daily run carries the occurrence the tick
names for it, so the first tick after the move queued nothing for that day. A
retired job's rows, such as `docker_prune`, keep their job id as the kind,
which no worker claims or deletes.

## The daily tasks keep the person's calendar

Every time above is read in the person's `timezone` preference, on the users
row `PERSON_EMAIL` names. No task, autotask or habit row records which user it
belongs to, so the person is the one user a job can ask.
`person_calendar_zone` in `life/person.py` answers UTC while the person has no
preference, and while no row carries `PERSON_EMAIL`.

The tick reads the zone on every pass, so a zone changed in settings moves the
next 01:00 at once. `run_autotasks` reads it on every run too. An autotask's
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
