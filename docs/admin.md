# Admin Dashboard

The admin area is the Vue app's `/admin` pages.
`ADMIN_SUBNAV` in `web/src/config/subnavLinks.ts` lists its tabs, and `/admin` redirects to Scheduler.
Every browser request is the one person, so no page or route checks for an admin.
The API mounts the admin router behind `caller`, like every other router.

## Scheduler

`/admin/scheduler` lists the job queue's recurring tasks, autotasks and autofun.
Each row shows the next due time, the pause, the last run and its outcome, with a failed run's error.
Each task can be paused, until a day or until resumed, and run now.
Its history is the task's finished rows in `jobs`. `docs/scheduler.md` describes the queue's tick.

## Config

`/admin/config` shows every section of the environment's configuration.
The containers read it at startup, so changing a value takes a redeploy.
A value is masked when its field name contains `key`, `secret`, `password` or `token`.
Masking goes by the name alone, so a secret stored under any other name is shown.

## Design

`/admin/design` previews the color themes against the shadow styles and the segmented toggle experiments.
It is a workbench for the design-style switcher rather than an admin function.

## Logs

The admin area has no log viewer.
Production's logs are read in the log store the cluster ships them to. Dev's and the test stack's are read with `./ops/lifeops {dev,testing} logs [service]`.
[Logging Configuration](logging-configuration.md) covers both.
