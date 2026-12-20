# Authentication

Every API request resolves to a user, to a scoped client, or to a refusal. The
dependencies that decide which are in `life/api/endpoints/auth.py`.

## Each caller enters through its own door

| Caller | Credential | How it reaches the API |
| --- | --- | --- |
| A person running `life` | Authelia access token from the device grant | `Authorization: Bearer` to `ichrisbirch.com/api/v1`, which the `life-bearer` router carries past ForwardAuth |
| A service, running `life` or calling the API itself | Authelia access token from the client-credentials grant | The same bearer route, with no person present |
| The Vue app in a browser | Authelia session | ForwardAuth on `ichrisbirch.com` injects `Remote-User` and `Remote-Email`; Vue calls `/api/v1/...` on the same origin |
| This app's own services | `X-Service-Key`, with `X-Internal-Service` or with `X-Application-ID` and `X-User-ID` | Internal network |

`authenticated_user` runs every user strategy and takes the first match. The
order is the OIDC access token, the Authelia headers, then the application
headers. FastAPI caches it per request, so a route that asks for the caller
twice looks the user up once.

The API signs no token of its own and accepts no password. A user row keeps its
password hash, and no strategy reads it.

## An access token is verified here, not at the edge

The device grant cannot request Authelia's `authelia.bearer.authz` scope, so
Traefik cannot authorize these tokens. `life/api/oidc_auth.py` verifies
them in-process instead, against Authelia's JWKS:

- the header `typ` is `at+jwt`, which is what keeps an id_token from the same
  issuer out;
- the RS256 signature matches a published key;
- `iss` matches `OIDC_ISSUER`, and `exp` is in the future;
- `client_id` starts with this product's CLI or service prefix.

Authelia leaves `aud` empty on both grants, so the `client_id` prefix is what
keeps another product's token out.

A token that fails any check answers one opaque 401 and never falls through to
a weaker strategy. Otherwise a junk token sent beside a forged `Remote-User`
header would be ignored, and the request would run as that header's user.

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

## Remote-User is read only where ForwardAuth set it

The edge runs ForwardAuth on `ichrisbirch.com` and `life.ichrisbirch.com`, and
one kind of request reaches the API without it. A bearer router on each host
carries any request holding `Authorization: Bearer` past it. On such a
request, a `Remote-User` header came from the client.

Two rules close it in this repo, whatever the edge does:

- The web container's Caddyfile passes `Remote-User`, `Remote-Email`,
  `Remote-Name` and `Remote-Groups` on to the API for `/api/*` alone, and
  deletes them on the API's other paths, `/.well-known/*` and `/health`. One
  Traefik router sends every path to the web container, so the Caddyfile is
  where they are stripped per path. A path added to the API's routes there
  deletes them too, unless it is under `/api`.
- The header strategy returns None for any request carrying an `Authorization`
  header, whatever that header holds.

So a bearer token no strategy accepts answers 401 rather than resolving the
headers. A valid one runs as its own user, even beside an admin's headers. A
bearer that is not an access token passes the OIDC strategy by. Without the
second rule, the request would then run as the account the headers named.
`tests/life/api/test_authelia_headers.py` holds both cases.

## The client_id prefix decides whether a token is a person or a scoped client

`life-cli-<machine>` is a person. The token must carry a non-empty `sub`, and it
resolves to the user `OIDC_CLI_USER_EMAIL` names.

`life-svc-<name>` is a service, running the CLI or calling the API itself. The
token must carry a non-empty `scp` list, and it becomes a `ScopedClient` that
never resolves to any user.

A missing `sub` cannot decide this. Authelia 4.39 leaves `sub` off a
client-credentials token, but RFC 9068 requires one. A release that adds it
would make a service token look like a person's, and every person's token here
acts as the account owner.

## A scoped client reaches only the routes its scopes list

`life/api/client_scopes.py` maps each scope to the
`(method, route template)` pairs it reaches. A template includes the router
prefix, so `/api/v1/tasks/{id}` covers every task.

A router with a route in `SCOPE_ROUTES` takes
`get_current_user_or_scoped_client`. It admits a scoped client only on a listed
route, and resolves everyone else exactly as `get_current_user` does. The other
routers that authenticate at the router take `get_current_user`, or
`get_admin_user`, which depends on it. Every other dependency that resolves a
user refuses a scoped client with 403. That holds when the request also sends a
`Remote-User` header, which the header strategy would otherwise resolve to that
account.

A handler that resolves the user through its own dependency refuses a scoped
client too. `RequestZone` takes `get_current_user_or_scoped_client` for that
reason, and a scoped client that names no `timezone` gets UTC.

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
