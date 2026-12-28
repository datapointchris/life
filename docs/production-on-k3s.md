# Production on k3s

Production runs in the `life` namespace of the homelab's k3s cluster. Flux deploys it, and nothing
else does: no host holds a checkout, a compose file or a deploy script.

## A release reaches the cluster as signed manifests

```text
push to main → release.yml → images life and life-web, sha-<12>
                           → vX.Y.Z, where the commits call for one
                           → ghcr.io/datapointchris/life/manifests:<X.Y.Z>, deploy/ pinned by digest
Flux OCIRepository (semver) → life-migrate: deploy/migrate/, the Job running alembic upgrade head
                            → life: deploy/app/, life-api and life-web, once the Job succeeds
```

- `release/pin-manifests` pins both images by digest into `deploy/`, and the workflow signs the
  images and the manifests keylessly. Flux applies nothing from a revision whose signature does not
  name `release.yml` on `main`.
- A push that cuts no version publishes no manifests, so Flux keeps the running release.
- The migration runs before the rollout, so the release still serving meets the new schema.
  [Database Migrations](database-migrations.md) says what that allows.

## The edge sends both hosts to the web container

`life.ichrisbirch.com` and `ichrisbirch.com` reach the cluster through the homelab's edge Traefik,
which runs Authelia's ForwardAuth on each browser request and adds `Life-Edge-Secret`. A request
carrying `Authorization` passes ForwardAuth, and the API judges its token alone.
[Authentication](authentication-architecture.md) has the rest.

Inside the namespace, every path reaches `life-web`, whose Caddyfile, `web/Caddyfile.docker`, sends
the API's paths to `life-api` and serves the page for the rest.

## The pods read their settings from the namespace

- `life-settings`, a ConfigMap, holds the keys that are not secret, such as `LIFE_PERSON_EMAIL` and the
  OpenTelemetry endpoints.
- `life-secrets` holds the secret keys, from OpenBao. homelab's `k3s-cluster/apps/life/` lists them.
- `postgres-app` holds the app role's login, and the migration Job reads the owner's from
  `postgres`. Both roles live on the cluster's Postgres, whose nightly dumps carry database `life`.

The homelab repo declares the namespace, the ConfigMap, the routes and the Flux objects, under
`k3s-cluster/apps/life/`.

## A migration with no downgrade is undone from the nightly dump

The cluster's Postgres dumps every database each night, and publishes a night only once it restores
into a fresh server. A migration that drops data has no downgrade, so undoing it means restoring
database `life` from the newest night taken before it ran. The homelab repo's backup docs hold that
restore, under "bucket-postgres-dumps".
