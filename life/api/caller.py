"""Who is asking: the one person, or a service client bounded by its scopes.

The edge's Authelia ForwardAuth is life's only browser login, so every request
that came through it is the person, whose users row is the one `PERSON_EMAIL`
names. The edge marks such a request with `Life-Edge-Secret`, and a request
with neither that header nor a bearer token is refused. Without the secret, any
host that reaches the API with life's Host header would be the person.

A request carrying `Authorization` is judged by its token alone, through
pyapiauth: a `life-cli-` token is the person, and a `life-svc-` token is a
`ScopedClient` that reaches only the routes `client_scopes.SCOPE_ROUTES` lists
for its scopes. A token pyapiauth cannot verify answers 401, and never falls
through to the edge secret.

No header naming a user is read. `Remote-User` and its siblings are whatever
the client typed wherever the edge does not set them.
"""

import functools
import hmac
from http import HTTPStatus
from typing import Annotated
from urllib.parse import urlsplit

import psycopg
import structlog
from fastapi import Depends
from fastapi import Request
from pyapiauth import LazyVerifier
from pyapiauth import person_prefix
from pyapiauth import service_prefix
from pyapiauth.fastapi_dependencies import caller_dependency
from pydantic import BaseModel
from sqlalchemy import select
from sqlalchemy.exc import OperationalError
from sqlalchemy.exc import ProgrammingError
from sqlalchemy.orm import Session
from starlette.datastructures import Headers
from starlette.responses import JSONResponse
from starlette.types import ASGIApp
from starlette.types import Receive
from starlette.types import Scope
from starlette.types import Send

from life import models
from life.api.client_scopes import permits
from life.api.client_scopes import reachable
from life.api.exceptions import ForbiddenException
from life.api.exceptions import Refusal
from life.api.exceptions import UnauthorizedException
from life.config import Settings
from life.config import get_settings
from life.database.session import create_session
from life.database.session import get_sqlalchemy_session
from life.models.record_change import bind_actor

logger = structlog.get_logger()

PRODUCT = 'life'
EDGE_SECRET_HEADER = 'Life-Edge-Secret'

# Cloudflare fronts the issuer's public hostname and answers 403 to an unidentified client.
# Measured 2026-08-14: `Python-urllib/3.12` is refused, while a named agent is served.
USER_AGENT = 'life-api (+https://ichrisbirch.com)'

# A write is any method but these, per RFC 9110 § 9.2.1.
SAFE_METHODS = frozenset({'GET', 'HEAD', 'OPTIONS'})
SAME_ORIGIN_FETCH_SITES = frozenset({'same-origin', 'none'})


class ScopedClient(BaseModel):
    """A verified `life-svc-` access token, which speaks for no person and reaches only the routes its scopes list."""

    client_id: str
    scopes: frozenset[str]


class PersonMissing(RuntimeError):
    """No users row carries `PERSON_EMAIL`, so no request can be the person."""


@functools.cache
def token_caller(issuer: str):
    """pyapiauth's bearer dependency for `issuer`, one per process.

    The verifier discovers the issuer's keys on its first token rather than at
    startup, so an Authelia outage leaves `/health` and the browser answering.
    """
    verifier = LazyVerifier(issuer, person_prefix(PRODUCT), service_prefix=service_prefix(PRODUCT), user_agent=USER_AGENT)
    return caller_dependency(verifier)


def the_person(session: Session, settings: Settings) -> models.User:
    """The users row `PERSON_EMAIL` names, or `PersonMissing`."""
    email = settings.auth.person_email
    if person := session.scalars(select(models.User).where(models.User.email == email)).first():
        return person
    raise PersonMissing(f'no users row carries PERSON_EMAIL {email!r}')


def refuse_to_start_without_the_person(settings: Settings) -> None:
    """Raise `PersonMissing` where no users row carries `PERSON_EMAIL`, and let any database error stop the start.

    It reads only `id` and `email`. A deploy starts the new color before it
    migrates, so a release that adds a users column still passes.

    Every dev and test stack starts the API first, then migrates and seeds
    through it. Outside production, a failed connection and a missing users
    table are that fresh database, so the start goes on and the initialization
    after it seeds the row. psycopg gives a failed connection no SQLSTATE, so a
    missing role reads the same as an outage there. Production's database holds
    the person at every deploy, so there every error stops the start.
    """
    try:
        with create_session(settings) as session:
            found = session.scalar(select(models.User.id).where(models.User.email == settings.auth.person_email))
    except (OperationalError, ProgrammingError) as error:
        fresh = isinstance(error, OperationalError) or isinstance(error.orig, psycopg.errors.UndefinedTable)
        if settings.ENVIRONMENT == 'production' or not fresh:
            raise
        logger.warning('person_unchecked_database_not_ready', error=type(error.orig).__name__)
        return
    if found is None:
        raise PersonMissing(f'no users row carries PERSON_EMAIL {settings.auth.person_email!r}')


def refuse_without_edge_secret(request: Request, settings: Settings) -> None:
    """401 for a request the edge did not send, which carries no `Life-Edge-Secret` or the wrong one.

    With no `EDGE_SECRET` configured every such request is refused, and only a
    bearer gets in. Production refuses to start that way.
    """
    presented = request.headers.get(EDGE_SECRET_HEADER)
    expected = settings.auth.edge_secret
    if presented is not None and expected and hmac.compare_digest(presented.encode('latin-1'), expected.encode()):
        return
    logger.warning('edge_secret_refused', presented=presented is not None, configured=bool(expected), path=request.url.path)
    raise UnauthorizedException(Refusal.INVALID_CREDENTIALS, logger)


def caller(
    request: Request,
    session: Annotated[Session, Depends(get_sqlalchemy_session)],
    settings: Annotated[Settings, Depends(get_settings)],
) -> models.User | ScopedClient:
    """The person, or a service client on a route its scopes list. Every write the request makes records who.

    FastAPI resolves this once per request, so a router and the `RequestZone`
    beneath it share one answer.
    """
    if 'Authorization' in request.headers:
        who = token_caller(settings.oidc.issuer)(request)
        if who.service:
            client = ScopedClient(client_id=who.client_id, scopes=who.scopes)
            if not permits(client.scopes, request.method, request.scope.get('route')):
                logger.warning('scoped_client_outside_scopes', client_id=client.client_id, path=request.url.path)
                raise ForbiddenException(f'{Refusal.OUTSIDE_CLIENT_SCOPES}; {reachable(client.scopes)}', logger)
            bind_actor(session, client.client_id)
            return client
        logger.debug('caller_person_by_token', client_id=who.client_id)
    else:
        refuse_without_edge_secret(request, settings)
    person = the_person(session, settings)
    bind_actor(session, person.email)
    return person


# A route `client_scopes.SCOPE_ROUTES` lists takes `CurrentCaller`, because a scoped client reaches it.
CurrentCaller = Annotated[models.User | ScopedClient, Depends(caller)]
CurrentUser = Annotated[models.User, Depends(caller)]


def cross_site_write_refusal(method: str, headers: Headers, trusted_origins: frozenset[str]) -> str | None:
    """Why a write is refused as cross-site, or None to let it through.

    The edge's session cookie rides on any request the browser makes, whoever
    made the page that sent it. So a form posted from another site, even a
    sibling under the cookie's domain, would write as the person. This is the
    check Go's `net/http.CrossOriginProtection` makes:

    - a safe method passes
    - an `Origin` in `trusted_origins` passes
    - `Sec-Fetch-Site` decides where a browser sent it: `same-origin` and `none` pass
    - with no `Sec-Fetch-Site`, an `Origin` must name the request's own host
    - a request with neither header came from no browser, and passes
    """
    if method in SAFE_METHODS:
        return None
    origin = headers.get('origin')
    if origin and origin in trusted_origins:
        return None
    if fetch_site := headers.get('sec-fetch-site'):
        return None if fetch_site in SAME_ORIGIN_FETCH_SITES else f'Sec-Fetch-Site is {fetch_site}'
    if not origin or urlsplit(origin).netloc == headers.get('host'):
        return None
    return f'Origin {origin} is not this host'


class RefuseCrossSiteWriteMiddleware:
    """Answers 403 to every write `cross_site_write_refusal` refuses, before any route runs."""

    def __init__(self, app: ASGIApp, trusted_origins: frozenset[str]) -> None:
        self.app = app
        self.trusted_origins = trusted_origins

    async def __call__(self, scope: Scope, receive: Receive, send: Send) -> None:
        if scope['type'] == 'http':
            headers = Headers(scope=scope)
            if reason := cross_site_write_refusal(scope['method'], headers, self.trusted_origins):
                logger.warning('cross_site_write_refused', method=scope['method'], path=scope['path'], reason=reason)
                # The shape every error from this API takes, which `main.error_response` builds.
                content = {'error': HTTPStatus.FORBIDDEN.phrase, 'message': f'Access denied: cross-site write refused; {reason}'}
                await JSONResponse(status_code=HTTPStatus.FORBIDDEN, content=content)(scope, receive, send)
                return
        await self.app(scope, receive, send)
