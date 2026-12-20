"""The routes a scoped client's token reaches, through the real app and the real dependency chain.

Each request carries a service token the identity provider stand-in in `tests/conftest.py` signs, so
pyapiauth verifies it and `caller` decides the route.
"""

import json
from collections.abc import Iterator
from pathlib import Path

import pytest
from fastapi import status

from life.api import API_PREFIX
from life.api.client_scopes import SCOPE_ROUTES
from life.api.exceptions import Refusal
from tests.factories import BookFactory
from tests.util import show_status_and_response

OVERVIEW = 'life.overview.read'
HABITS = 'life.habits.read'
TASKS = 'life.tasks.read'
ARTICLES = 'life.articles.read'
BOOKS = 'life.books.read'
SINCE = 'since=2026-01-01T00:00:00Z&until=2026-02-01T00:00:00Z'
SCOPES_DOCUMENT = Path(__file__).parent / 'testdata' / 'client-scopes.json'

# One request per route any scope lists, keyed by its template. The windowed lists carry the
# `--since` and `--until` a day's or a week's history is read with. `{book_id}` is a book the test
# creates.
SCOPED_URLS = {
    f'{API_PREFIX}/articles': f'/articles?{SINCE}',
    f'{API_PREFIX}/articles/current': '/articles/current',
    f'{API_PREFIX}/books': f'/books?{SINCE}',
    f'{API_PREFIX}/books/search': '/books/search?q=Test',
    f'{API_PREFIX}/books/{{id}}': '/books/{book_id}',
    f'{API_PREFIX}/countdowns': '/countdowns',
    f'{API_PREFIX}/events': '/events?when=upcoming',
    f'{API_PREFIX}/habits/completed': f'/habits/completed?{SINCE}',
    f'{API_PREFIX}/habits/day': '/habits/day',
    f'{API_PREFIX}/tasks': f'/tasks?status=completed&{SINCE}',
}
# The URL and body of each write any scope lists.
SCOPED_WRITES = {
    ('POST', f'{API_PREFIX}/articles'): (
        '/articles',
        {'title': 'Saved by a service', 'url': 'https://example.com/scoped', 'save_date': '2026-01-01T00:00:00Z', 'source_key': 'scoped/1'},
    ),
}


def scoped_routes() -> Iterator[tuple[str, str, str]]:
    for scope, routes in SCOPE_ROUTES.items():
        for method, template in routes:
            yield scope, method, template


SCOPED_ROUTES = sorted(scoped_routes())


@pytest.fixture
def as_service(txn_api_trusting, identity_provider):
    """`as_service(scope)(method, url, json=...)` sends a request bearing a service token that holds `scope`."""
    client, _ = txn_api_trusting

    def holding(scope: str):
        headers = identity_provider.bearer(identity_provider.service_claims(scope))
        return lambda method, url, **kwargs: client.request(method, url, headers=headers, **kwargs)

    return holding


@pytest.mark.parametrize(('scope', 'method', 'template'), SCOPED_ROUTES)
def test_a_scoped_client_reaches_every_route_its_scope_lists(as_service, scope, method, template):
    url, body = SCOPED_WRITES[(method, template)] if (method, template) in SCOPED_WRITES else (SCOPED_URLS[template], None)
    if '{book_id}' in url:
        url = url.format(book_id=BookFactory.create().id)
    response = as_service(scope)(method, url, json=body)
    assert response.is_success, show_status_and_response(response)


@pytest.mark.parametrize(
    ('scope', 'method', 'url'),
    [
        (OVERVIEW, 'POST', '/tasks'),
        (OVERVIEW, 'GET', '/habits'),
        (OVERVIEW, 'GET', '/recipes'),
        (OVERVIEW, 'GET', '/users/me'),
        (OVERVIEW, 'GET', '/users/1'),
        (HABITS, 'GET', '/habits/day'),
        (TASKS, 'GET', '/tasks/completed'),
        (ARTICLES, 'GET', '/articles/current'),
        (ARTICLES, 'POST', '/articles'),
        (BOOKS, 'GET', '/articles'),
        (BOOKS, 'PATCH', '/books/1'),
    ],
    ids=[
        'overview-write-on-a-scoped-router',
        'overview-unlisted-read-on-a-scoped-router',
        'overview-unscoped-router',
        'overview-current-user',
        'overview-user-or-none',
        'habits-a-read-only-overview-lists',
        'tasks-unlisted-read-on-a-scoped-router',
        'articles-a-read-only-overview-lists',
        'articles-read-cannot-write',
        'books-another-scopes-route',
        'books-read-cannot-write',
    ],
)
def test_a_scoped_client_is_refused_off_its_scopes(as_service, scope, method, url):
    response = as_service(scope)(method, url, json={'name': 'written by a scoped client'})
    assert response.status_code == status.HTTP_403_FORBIDDEN, show_status_and_response(response)
    message = response.json()['message']
    assert Refusal.OUTSIDE_CLIENT_SCOPES in message
    assert all(f'{method} {template}' in message for method, template in SCOPE_ROUTES[scope])


def test_a_scope_the_table_does_not_name_reaches_nothing(as_service):
    response = as_service('life.unknown')('GET', '/tasks')
    assert response.status_code == status.HTTP_403_FORBIDDEN, show_status_and_response(response)


def test_the_document_the_cli_reads_holds_the_scope_table():
    """The CLI's suite holds the scope it requests, and every request it sends, against this file.

    Its fake provider grants the scope the CLI spells, so a scope renamed here would otherwise pass
    both suites and answer 403 to every service run. A stale file is rewritten here and the test
    fails, so the change is committed beside the table.
    """
    table = {scope: sorted(f'{method} {template}' for method, template in SCOPE_ROUTES[scope]) for scope in sorted(SCOPE_ROUTES)}
    document = json.dumps(table, indent=2) + '\n'
    if not SCOPES_DOCUMENT.exists() or SCOPES_DOCUMENT.read_text() != document:
        SCOPES_DOCUMENT.parent.mkdir(exist_ok=True)
        SCOPES_DOCUMENT.write_text(document)
        pytest.fail(f'{SCOPES_DOCUMENT} did not hold SCOPE_ROUTES and has been rewritten; commit it')
