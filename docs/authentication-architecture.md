# Authentication

Every API request is the one person, a scoped client, or a refusal. `caller` in
`life/api/caller.py` decides which, and every router depends on it.

## Each caller enters through its own door

| Caller | Credential | How it reaches the API |
| --- | --- | --- |
| A person running `life` | Authelia access token from the device grant | `Authorization: Bearer` to `life.ichrisbirch.com/api/v1`, which the edge's bearer router carries past ForwardAuth |
| A service, running `life` or calling the API itself | Authelia access token from the client-credentials grant | The same bearer route, with no person present |
| The Vue app in a browser | Authelia session | ForwardAuth passes the request, and the edge adds `Life-Edge-Secret`. Vue calls `/api/v1/...` on the same origin |

The browser and a `life-cli-` token are the same person: the users row whose
email is `PERSON_EMAIL`. A `life-svc-` token is a `ScopedClient`, which acts as
no user. Every write records who made it, through `bind_actor`: the person's
email, or the service's client id.

The API signs no token of its own and accepts no password. It reads no header
that names a user. `Remote-User`, `Remote-Email` and their siblings are
whatever the client typed wherever the edge does not set them, so nothing here
reads them.

```python
# ~/webapps/life/life/api/caller.py
def caller(request, session, settings) -> models.User | ScopedClient:
    if 'Authorization' in request.headers:
        who = token_caller(settings.oidc.issuer)(request)  # pyapiauth: 401 for any token it cannot verify
        if who.service:
            ...                                            # 403 off its scopes, else the ScopedClient
            return client
    else:
        refuse_without_edge_secret(request, settings)      # 401 without Life-Edge-Secret
    return the_person(session, settings)                   # the PERSON_EMAIL row
```

## A request with no bearer is the person only when the edge sent it

Without a check, any host that reaches the API with life's Host header would
be the person, and would spend model calls as them. A LAN host can reach the
host the edge proxies to, so the edge marks what it sends. After ForwardAuth
passes a browser request, the edge's `life-edge-secret` middleware adds
`Life-Edge-Secret`. `caller` compares it with `EDGE_SECRET` through
`hmac.compare_digest`, and answers 401 when it is missing or wrong.

- **Production refuses to start without `EDGE_SECRET`**, because every browser
  request would then answer 401.
- **The edge's bearer and protected-resource routers send no secret.** A bearer
  request is judged by its token alone, and `/.well-known/oauth-protected-resource`
  takes no caller.
- **`/health` takes no caller**, so the container's healthcheck needs no secret.
- **The deploy's smoke call reaches the API inside its container**, not through
  the edge. `scripts/deploy-homelab.sh` has the container send its own
  `EDGE_SECRET`, and `life/api/smoke_tests.py` sends it to each in-process probe.
- **The dev and test Traefik send a test value** from their
  `dev-authelia-sim` and `test-authelia-sim` middlewares, which `tests/testing.env`
  and `.env.example` also hold.

## A token is verified here, not at the edge

The device grant cannot request Authelia's `authelia.bearer.authz` scope, so
Traefik cannot authorize these tokens. pyapiauth's `caller_dependency` verifies
them in-process instead, against Authelia's JWKS:

- the header `typ` is `at+jwt`, which is what keeps an id_token from the same
  issuer out;
- the RS256 signature matches a published key;
- `iss` matches `OIDC_ISSUER`, and `exp` is in the future;
- `client_id` starts with `life-cli-` or `life-svc-`, pyapiauth's
  `person_prefix('life')` and `service_prefix('life')`.

Authelia leaves `aud` empty on both grants, so the `client_id` prefix is what
keeps another product's token out.

Any request carrying `Authorization` is judged by its token alone. A non-Bearer
scheme, a bearer that is no JWT, a JWT of another `typ`, and a forged one each
answer one opaque 401. None falls through to the edge secret, so a junk token
sent beside a stolen secret still answers 401. An issuer that cannot be reached
answers 503. The verifier discovers the issuer's keys on its first token rather
than at startup, so an Authelia outage leaves `/health` and the browser
answering.

## The issuer is published without a credential

`life auth login <url>` learns which issuer to log in through from the API's RFC
9728 metadata, before it holds a token. `life/api/protected_resource.py`
serves `{"resource": PUBLIC_URL, "authorization_servers": [OIDC_ISSUER]}` with no
authentication, and serves nothing while `PUBLIC_URL` is unset. The CLI refuses
the document unless `resource` matches the URL it was given exactly, so
`PUBLIC_URL` is set per deployment rather than derived from a request.

The resource is `https://life.ichrisbirch.com`, the address the CLI's config
names and the audience its Authelia clients list. RFC 9728 puts its document at
`/.well-known/oauth-protected-resource`, beside `/api`. The web container's
Caddyfile, `web/Caddyfile.docker`, sends that path to the API, and the edge
needs a router of its own for it, since a request without a token otherwise
meets ForwardAuth.

## The person's row must exist before the API starts

`PERSON_EMAIL` names the person's users row. The database's initialization,
`insert_person` in `life/database/initialization.py`, creates it on a fresh
database. `password`, `is_admin`, `alternative_id` and `last_login` are still
NOT NULL, so the seed fills each with a value nothing reads as a login. The API's
lifespan raises `PersonMissing` when the users table holds no row carrying the
email, so the process stops rather than answering every request 500. In
production that fails the new color's health check, and the live color keeps
serving.

Every stack starts the API before it migrates and seeds, through the running
API container. A fresh database therefore has no login for the API's role, or
no users table, when the API first starts. The lifespan logs
`person_unchecked_database_not_initialized` there and starts, and the
initialization that follows creates the row.

## The client_id prefix decides whether a token is a person or a scoped client

`life-cli-<machine>` is the person. The token must carry a non-empty `sub`, and
it is the users row `PERSON_EMAIL` names, as a browser request is.

`life-svc-<name>` is a service, running the CLI or calling the API itself. The
token must carry a non-empty `scp` list, and it becomes a `ScopedClient` that
never resolves to any user.

A missing `sub` cannot decide this. Authelia 4.39 leaves `sub` off a
client-credentials token, but RFC 9068 requires one. A release that adds it
would make a service token look like a person's.

## A cross-site write is refused before any route runs

The edge's session cookie rides on any request the browser makes, whoever made
the page that sent it. A form posted from another site, or from a sibling under
the cookie's domain, would write as the person. Neither SameSite nor a CORS
preflight stops a form-encoded POST.

`RefuseCrossSiteWriteMiddleware` answers 403 to such a write. It makes the
check Go's `net/http.CrossOriginProtection` makes:

- `GET`, `HEAD` and `OPTIONS` pass;
- an `Origin` that `TRUSTED_WRITE_ORIGINS` lists passes;
- `Sec-Fetch-Site` of `same-origin` or `none` passes, and any other value is refused;
- with no `Sec-Fetch-Site`, an `Origin` must name the request's own host;
- a request with neither header came from no browser, and passes.

Production serves the page and the API from one origin, so it trusts no other.
The dev and test pages call the API from their own host, so each stack lists
its page in `TRUSTED_WRITE_ORIGINS`.

## A scoped client reaches only the routes its scopes list

`life/api/client_scopes.py` maps each scope to the
`(method, route template)` pairs it reaches. A template includes the router
prefix, so `/api/v1/tasks/{id}` covers every task.

Every router takes `caller`, which admits a scoped client only on a route
listed for one of its scopes and answers 403 on every other. A handler on a
listed route takes `CurrentCaller`, because a scoped client reaches it, and
`RequestZone` gives a scoped client that names no `timezone` UTC.

**A read scope lists the routes one CLI command reads.** A service computing
the same view over HTTP holds the scope named for that command, so its comment
in `SCOPE_ROUTES` names the command. `life overview` has no route of its own. It
fans out to every list a lane draws from, so `life.overview.read` lists each of
them and renders every lane alone.

**A write scope lists the one create a service saves through.**
`life.articles.write` reaches `POST /api/v1/articles`. A body naming a
`source_key` makes that create safe to repeat: the same body again answers 200
with the article it saved, and another body answers 409 and changes nothing.
The audit trail records each write under the client's id.

A body whose URL a person already saved, under no key, adopts that article. It
answers 200 with `adopted: true`, and the article takes the key and keeps every
other field of its own, so nothing else in the body is applied. A repeat of that
body answers 200 from then on. Deleting an article frees its key, so a client
that sends the body again saves the article again. A client delivering each item
once never meets that.

`permits` matches a template exactly. `tests/life/api/test_client_scopes.py`
requests every listed route as a scoped client and requires its success status,
so a renamed path parameter fails it with 403.

A refused scoped client's 403 message names the routes its scopes reach. The same
test file writes the table to `tests/life/api/testdata/client-scopes.json`.
The CLI's suite runs `life overview` as a service, in
`TestService_OverviewSendsOnlyRoutesTheRequestedScopeReaches`, and requires
every request it sends to match a route listed there for the scope the CLI
requests. A `{name:path}` template matches any segments, as FastAPI's path
converter does.
