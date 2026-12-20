# Admin Dashboard

The admin area is the Vue app's `/admin` pages.
`ADMIN_SUBNAV` in `web/src/config/subnavLinks.ts` lists its tabs, and `/admin` redirects to Scheduler.
Every browser request is the one person, so no page or route checks for an admin.
The API mounts the admin router behind `caller`, like every other router.

## Scheduler

`/admin/scheduler` lists the APScheduler jobs in the jobstore with their next run.
Each can be paused, resumed or deleted.
The page also shows the run history the scheduler records in the database.

## Config

`/admin/config` shows every section of the environment's configuration.
The containers read it at startup, so changing a value takes a redeploy.
A value is masked when its field name contains `key`, `secret`, `password` or `token`.
Masking goes by the name alone, so a secret stored under any other name is shown.

## Smoke tests

`POST /admin/smoke-tests` has no page.
The blue/green deploy, `lifeops dev smoke` and `lifeops prod smoke` call it.
It calls the GET routes that `discover_get_endpoints` in `life/api/smoke_tests.py` selects, and reports each status.
It runs in-process through `httpx2.ASGITransport`, as the person.
A route with a path parameter or a required query parameter is skipped, because there is no value to call it with.
The `/auth/` routes and the route names in `SKIP_NAMES` are skipped too.
A green report says nothing about a skipped route.

## Design

`/admin/design` previews the color themes against the shadow styles and the segmented toggle experiments.
It is a workbench for the design-style switcher rather than an admin function.

## Logs

The admin area has no log viewer.
Service logs are read in the host's log store, or from a terminal with `./ops/lifeops {dev,testing,prod} logs [service]`.
[Logging Configuration](logging-configuration.md) covers both.
